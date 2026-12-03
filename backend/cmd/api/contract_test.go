package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	authdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/delivery"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
)

// The contract tests read backend/api/openapi.yaml and compare it with the
// routes newServer registers. They need no database, so they also run under
// -short. Every identifier of this file starts with ct so it cannot clash
// with wiring.go or wiring_test.go.

const ctSpecPath = "../../api/openapi.yaml"

// ctMethods are the operation keys of an OpenAPI path item this API uses.
var ctMethods = []string{"get", "put", "post", "patch", "delete", "head", "options"}

// ctNopMailer sends nothing: building the server never sends mail.
type ctNopMailer struct{}

func (ctNopMailer) Send(context.Context, string, string, string) error { return nil }

// ctRoutes returns the patterns newServer registers, built as main builds
// it but without a database (building it opens no connection).
func ctRoutes(t *testing.T) []string {
	t.Helper()
	cfg := config.Config{
		SessionTTL:   720 * time.Hour,
		CookieSecure: true,
		PublicOrigin: "https://app.example.pe",
	}
	return newServer(cfg, nil, ctNopMailer{}, slog.New(slog.DiscardHandler), time.Now).Routes()
}

// ctLoadSpec reads and parses the contract. Mapping keys are always
// strings, so 200 and '200' are the same response code.
func ctLoadSpec(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(ctSpecPath)
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("no existe el contrato %s (backend/api/openapi.yaml): escríbelo en OpenAPI 3.1 con todas las rutas del router", ctSpecPath)
	}
	if err != nil {
		t.Fatalf("no se pudo leer el contrato %s: %v", ctSpecPath, err)
	}
	var v any
	if err := yaml.Unmarshal(raw, &v); err != nil {
		t.Fatalf("el contrato %s no es YAML válido: %v", ctSpecPath, err)
	}
	doc, ok := ctNormalize(v).(map[string]any)
	if !ok {
		t.Fatalf("el contrato %s debe ser un objeto YAML en su raíz", ctSpecPath)
	}
	return doc
}

// ctNormalize turns every mapping into map[string]any.
func ctNormalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = ctNormalize(e)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[fmt.Sprint(k)] = ctNormalize(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = ctNormalize(e)
		}
		return out
	default:
		return v
	}
}

// ctMap returns v as a mapping, or nil when it is not one.
func ctMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

type ctOperation struct {
	method string // upper case
	path   string
	op     map[string]any
}

func (o ctOperation) String() string { return o.method + " " + o.path }

// ctOperations lists the operations of the contract sorted by
// "METHOD path".
func ctOperations(t *testing.T, doc map[string]any) []ctOperation {
	t.Helper()
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatalf("el contrato no tiene un objeto paths")
	}
	var ops []ctOperation
	for path, item := range paths {
		for _, m := range ctMethods {
			raw, ok := ctMap(item)[m]
			if !ok {
				continue
			}
			op := ctMap(raw)
			if op == nil {
				t.Errorf("%s %s: la operación debe ser un objeto", strings.ToUpper(m), path)
				op = map[string]any{}
			}
			ops = append(ops, ctOperation{method: strings.ToUpper(m), path: path, op: op})
		}
	}
	slices.SortFunc(ops, func(a, b ctOperation) int { return strings.Compare(a.String(), b.String()) })
	return ops
}

// ctFind returns the operation "METHOD path" of the contract.
func ctFind(t *testing.T, ops []ctOperation, route string) (ctOperation, bool) {
	t.Helper()
	for _, o := range ops {
		if o.String() == route {
			return o, true
		}
	}
	t.Errorf("%s: el contrato no documenta esta operación", route)
	return ctOperation{}, false
}

// ctResolve returns the node a local $ref points to ("#/components/…"),
// with JSON Pointer escapes (~1, ~0) decoded.
func ctResolve(doc map[string]any, ref string) (any, bool) {
	if !strings.HasPrefix(ref, "#/components/") {
		return nil, false
	}
	var node any = doc
	for _, seg := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		seg = strings.ReplaceAll(strings.ReplaceAll(seg, "~1", "/"), "~0", "~")
		m := ctMap(node)
		next, ok := m[seg]
		if m == nil || !ok {
			return nil, false
		}
		node = next
	}
	return node, true
}

// ctDeref follows $ref until it reaches a node without one.
func ctDeref(doc map[string]any, v any) (map[string]any, bool) {
	for range 10 {
		m := ctMap(v)
		if m == nil {
			return nil, false
		}
		ref, ok := m["$ref"].(string)
		if !ok {
			return m, true
		}
		if v, ok = ctResolve(doc, ref); !ok {
			return nil, false
		}
	}
	return nil, false // a $ref cycle
}

const ctErrorRef = "#/components/schemas/Error"

// ctReturnsError reports whether resp, an entry of an operation's
// responses, answers JSON with the shared Error schema, directly or through
// components/responses.
func ctReturnsError(doc map[string]any, resp any) bool {
	r, ok := ctDeref(doc, resp)
	if !ok {
		return false
	}
	schema := ctMap(ctMap(ctMap(r["content"])["application/json"])["schema"])
	return schema["$ref"] == ctErrorRef
}

var ct2xx = regexp.MustCompile(`^2([0-9][0-9]|XX)$`)

// ctRefs collects every $ref of the document with where it appears.
func ctRefs(v any, where string, out map[string]string) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if k == "$ref" {
				if s, ok := e.(string); ok {
					out[where] = s
					continue
				}
			}
			ctRefs(e, where+"/"+k, out)
		}
	case []any:
		for i, e := range x {
			ctRefs(e, fmt.Sprintf("%s/%d", where, i), out)
		}
	}
}

func ctHasString(v any, want string) bool {
	list, _ := v.([]any)
	return slices.Contains(list, any(want))
}

// ctSecurity returns the security requirements that apply to op: its own
// when it declares them, else the document's.
func ctSecurity(doc, op map[string]any) []any {
	if s, ok := op["security"]; ok {
		list, _ := s.([]any)
		return list
	}
	list, _ := doc["security"].([]any)
	return list
}

// ctRequiresCookie reports whether every alternative of security asks for
// one of the cookie schemes, so the operation cannot be called without it.
func ctRequiresCookie(security []any, cookieSchemes []string) bool {
	if len(security) == 0 {
		return false
	}
	for _, alt := range security {
		req := ctMap(alt)
		if !slices.ContainsFunc(cookieSchemes, func(s string) bool { _, ok := req[s]; return ok }) {
			return false
		}
	}
	return true
}

// ctCookieSchemes returns the names of the apiKey schemes that read the
// session cookie.
func ctCookieSchemes(t *testing.T, doc map[string]any) []string {
	t.Helper()
	var names []string
	for name, raw := range ctMap(ctMap(doc["components"])["securitySchemes"]) {
		s, _ := ctDeref(doc, raw)
		if s["type"] == "apiKey" && s["in"] == "cookie" && s["name"] == authdelivery.CookieName {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		t.Fatalf("components.securitySchemes debe tener un esquema type: apiKey, in: cookie, name: %q", authdelivery.CookieName)
	}
	return names
}

func TestRoutesMatchOpenAPI(t *testing.T) {
	doc := ctLoadSpec(t)
	var spec []string
	for _, o := range ctOperations(t, doc) {
		spec = append(spec, o.String())
	}
	routes := ctRoutes(t)
	slices.Sort(routes)
	slices.Sort(spec)
	if slices.Equal(routes, spec) {
		return
	}
	var undocumented, unrouted []string
	for _, r := range routes {
		if !slices.Contains(spec, r) {
			undocumented = append(undocumented, r)
		}
	}
	for _, s := range spec {
		if !slices.Contains(routes, s) {
			unrouted = append(unrouted, s)
		}
	}
	t.Fatalf("el router y el contrato no coinciden:\nrutas sin documentar: %v\noperaciones documentadas sin ruta: %v\nrouter=%v\ncontrato=%v",
		undocumented, unrouted, routes, spec)
}

func TestOpenAPI_IsVersion31AndEveryOperationIsComplete(t *testing.T) {
	doc := ctLoadSpec(t)

	if v, _ := doc["openapi"].(string); !regexp.MustCompile(`^3\.1\.[0-9]+$`).MatchString(v) {
		t.Errorf("openapi debe ser un texto 3.1.x (por ejemplo \"3.1.0\"), tiene %#v", doc["openapi"])
	}

	// The shared error body: {"error":{"code":"…","message":"…"}}.
	errSchema, ok := ctDeref(doc, ctMap(ctMap(doc["components"])["schemas"])["Error"])
	if !ok {
		t.Errorf("falta el esquema compartido de error %s", ctErrorRef)
	} else {
		detail, _ := ctDeref(doc, ctMap(errSchema["properties"])["error"])
		if !ctHasString(errSchema["required"], "error") || detail == nil {
			t.Errorf("%s debe exigir la propiedad error (required: [error])", ctErrorRef)
		}
		for _, p := range []string{"code", "message"} {
			prop := ctMap(ctMap(detail["properties"])[p])
			if !ctHasString(detail["required"], p) || prop["type"] != "string" {
				t.Errorf("%s debe exigir error.%s de tipo string", ctErrorRef, p)
			}
		}
	}

	ops := ctOperations(t, doc)
	if len(ops) == 0 {
		t.Fatalf("el contrato no documenta ninguna operación")
	}
	seenIDs := map[string]string{}
	for _, o := range ops {
		id, _ := o.op["operationId"].(string)
		switch {
		case strings.TrimSpace(id) == "":
			t.Errorf("%s: falta operationId", o)
		case seenIDs[id] != "":
			t.Errorf("%s: el operationId %q ya lo usa %s", o, id, seenIDs[id])
		default:
			seenIDs[id] = o.String()
		}
		if s, _ := o.op["summary"].(string); strings.TrimSpace(s) == "" {
			t.Errorf("%s: falta summary", o)
		}
		responses := ctMap(o.op["responses"])
		if len(responses) == 0 {
			t.Errorf("%s: falta responses", o)
			continue
		}
		var codes []string
		for code := range responses {
			codes = append(codes, code)
		}
		slices.Sort(codes)
		if !slices.ContainsFunc(codes, ct2xx.MatchString) {
			t.Errorf("%s: debe documentar al menos una respuesta 2xx (tiene %v)", o, codes)
		}
		for _, code := range codes {
			if ct2xx.MatchString(code) {
				continue
			}
			if !ctReturnsError(doc, responses[code]) {
				t.Errorf("%s: la respuesta %s debe devolver application/json con schema $ref: '%s' (directo o vía components/responses)", o, code, ctErrorRef)
			}
		}
	}

	refs := map[string]string{}
	ctRefs(doc, "#", refs)
	var where []string
	for w := range refs {
		where = append(where, w)
	}
	slices.Sort(where)
	for _, w := range where {
		if _, ok := ctResolve(doc, refs[w]); !ok {
			t.Errorf("%s: $ref %q no apunta a un componente existente (#/components/…)", w, refs[w])
		}
	}
}

func TestOpenAPI_SessionRoutesDeclareTheCookie(t *testing.T) {
	doc := ctLoadSpec(t)
	schemes := ctCookieSchemes(t, doc)
	ops := ctOperations(t, doc)

	for _, route := range []string{
		"GET /api/auth/me",
		"POST /api/auth/logout",
		"GET /api/organization",
		"PUT /api/organization/hours",
	} {
		o, ok := ctFind(t, ops, route)
		if !ok {
			continue
		}
		if !ctRequiresCookie(ctSecurity(doc, o.op), schemes) {
			t.Errorf("%s necesita sesión: su security debe exigir la cookie %q (esquemas %v), tiene %v",
				route, authdelivery.CookieName, schemes, ctSecurity(doc, o.op))
		}
	}

	for _, route := range []string{
		"GET /healthz",
		"POST /api/auth/signup",
		"POST /api/auth/login",
		"POST /api/auth/password-reset/request",
		"POST /api/auth/password-reset/confirm",
	} {
		o, ok := ctFind(t, ops, route)
		if !ok {
			continue
		}
		if sec := ctSecurity(doc, o.op); len(sec) != 0 {
			t.Errorf("%s es pública: debe tener security: [] o ninguna exigencia, tiene %v", route, sec)
		}
	}

	// Whatever asks for the cookie answers 401 without it.
	for _, o := range ops {
		if !ctRequiresCookie(ctSecurity(doc, o.op), schemes) {
			continue
		}
		if _, ok := ctMap(o.op["responses"])["401"]; !ok {
			t.Errorf("%s exige la cookie de sesión: debe documentar la respuesta 401", o)
		}
	}
}

func TestOpenAPI_MutatingAPIRoutesDocumentOriginAndMediaTypeErrors(t *testing.T) {
	doc := ctLoadSpec(t)
	checked := 0
	for _, o := range ctOperations(t, doc) {
		if !strings.HasPrefix(o.path, "/api/") || !slices.Contains([]string{"POST", "PUT", "PATCH", "DELETE"}, o.method) {
			continue
		}
		checked++
		responses := ctMap(o.op["responses"])
		for _, want := range []struct{ code, why string }{
			{"403", "Origin distinto de PUBLIC_ORIGIN (auth.bad_origin)"},
			{"415", "cuerpo que no es application/json (request.unsupported_media_type)"},
		} {
			if _, ok := responses[want.code]; !ok {
				t.Errorf("%s pasa por RequireSameOrigin: debe documentar %s, %s", o, want.code, want.why)
			}
		}
	}
	if checked == 0 {
		t.Fatalf("el contrato no tiene operaciones POST, PUT, PATCH ni DELETE bajo /api/")
	}
}
