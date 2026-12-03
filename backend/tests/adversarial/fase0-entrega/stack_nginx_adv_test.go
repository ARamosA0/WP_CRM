package adversarial_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

// leaks are fragments that only appear in files outside the build.
var leaks = []string{
	"root:x:0:0",              // /etc/passwd
	"proxy_pass",              // nginx.conf
	"client_max_body_size",    // nginx.conf
	"DATABASE_URL",            // .env
	"[core]",                  // .git/config
	"repositoryformatversion", // .git/config
	"\"devDependencies\"",     // package.json
}

// frontend/app/nginx.conf: nginx sirve `root /usr/share/nginx/html` y las
// rutas de la app caen en index.html. Nada fuera de dist debe salir, ni con
// "..", ni codificado, ni con barras dobles. Se envía la ruta tal cual por
// TCP, sin que el cliente la normalice.
func TestAdvCompose_Nginx_DoesNotServeFilesOutsideDist(t *testing.T) {
	needStack(t)
	paths := []string{
		"/../etc/passwd",
		"/../../../../../../etc/passwd",
		"/%2e%2e/%2e%2e/etc/passwd",
		"/%2E%2E%2F%2E%2E%2Fetc%2Fpasswd",
		"/..%2f..%2f..%2fetc%2fpasswd",
		"/assets/../../etc/passwd",
		"/assets/..%2f..%2f..%2fetc/passwd",
		"/assets/%2e%2e/%2e%2e/%2e%2e/etc/passwd",
		"/assets/..\\..\\..\\etc\\passwd",
		"//etc/passwd",
		"/etc/passwd",
		"/.env",
		"/.env.local",
		"/app/.env",
		"/app/nginx.conf",
		"/nginx.conf",
		"/etc/nginx/conf.d/default.conf",
		"/../etc/nginx/conf.d/default.conf",
		"/assets/../../../etc/nginx/conf.d/default.conf",
		"/usr/share/nginx/html/../../../../etc/passwd",
		"/.gi%74/config",
		"/package.json",
		"/app/package.json",
		"/api/../../etc/passwd",
		"/api/..%2f..%2f..%2fetc%2fpasswd",
		"/sw.js/../../etc/passwd",
		"/workbox-x.js/..%2f..%2fetc/passwd",
		"/%00/etc/passwd",
		"/assets/%00.js",
	}
	for _, p := range paths {
		st, h, body := rawGET(t, "localhost:8088", p)
		for _, leak := range leaks {
			if strings.Contains(body, leak) {
				t.Errorf("GET %s → %d expuso un archivo fuera de dist (contiene %q):\n%.400s", p, st, leak, body)
			}
		}
		spa := st == http.StatusOK && strings.Contains(body, `<div id="root">`)
		switch {
		case st == http.StatusBadRequest, st == http.StatusNotFound, spa:
		default:
			t.Errorf("GET %s → %d (%s), se esperaba 400, 404 o index.html: %.200s", p, st, h.Get("Content-Type"), body)
		}
	}
}

func cacheable(h http.Header) string {
	cc := strings.ToLower(strings.Join(h.Values("Cache-Control"), ", "))
	if strings.Contains(cc, "public") || strings.Contains(cc, "immutable") {
		return "Cache-Control: " + cc
	}
	if m := regexp.MustCompile(`max-age=(\d+)`).FindStringSubmatch(cc); m != nil && m[1] != "0" {
		return "Cache-Control: " + cc
	}
	if e := h.Get("Expires"); e != "" {
		return "Expires: " + e
	}
	return ""
}

// nginx.conf: solo /assets/ se guarda para siempre; vite.config.ts: "The
// API must never be answered from the cache". nginx no debe agregar
// cabeceras de caché a /api ni contestar desde una caché suya: dos sesiones
// distintas ven cada una su perfil, y una petición condicional no recibe
// 304.
func TestAdvCompose_Nginx_DoesNotCacheAPI(t *testing.T) {
	needStack(t)
	st, h, body, err := get(appURL+"/api/auth/me", nil)
	if err != nil || st != http.StatusUnauthorized || errCode(body) != "auth.required" {
		t.Fatalf("GET /api/auth/me sin sesión = %d %v %s", st, err, body)
	}
	if c := cacheable(h); c != "" {
		t.Errorf("/api/auth/me sin sesión sale con %s", c)
	}

	noStoreNoted := false
	emailA, emailB := uniqueEmail("cache-a"), uniqueEmail("cache-b")
	a, b := mustSignup(t, appURL, emailA), mustSignup(t, appURL, emailB)
	for i := range 3 {
		for _, s := range []struct {
			c     *http.Cookie
			email string
		}{{a, emailA}, {b, emailB}} {
			req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, appURL+"/api/auth/me", nil)
			req.AddCookie(s.c)
			req.Header.Set("If-None-Match", "*")
			req.Header.Set("If-Modified-Since", "Fri, 01 Jan 2100 00:00:00 GMT")
			st, h, body, err := do(req)
			if err != nil || st != http.StatusOK {
				t.Fatalf("vuelta %d: /api/auth/me de %s = %d %v %s", i, s.email, st, err, body)
			}
			if !strings.Contains(body, s.email) {
				t.Errorf("vuelta %d: /api/auth/me con la sesión de %s devolvió otro perfil: %s", i, s.email, body)
			}
			if c := cacheable(h); c != "" {
				t.Errorf("/api/auth/me con sesión sale con %s", c)
			}
			if h.Get("Cache-Control") == "" && !noStoreNoted {
				noStoreNoted = true
				t.Logf("OBSERVACIÓN: /api/auth/me (datos de la cuenta) sale sin Cache-Control: no-store; hoy no hace falta porque no lleva validadores")
			}
		}
	}
}

func jsonOfSize(n int) io.Reader {
	pre, post := `{"email":"`, `"}`
	return io.MultiReader(strings.NewReader(pre), strings.NewReader(strings.Repeat("a", n-len(pre)-len(post))), strings.NewReader(post))
}

// nginx.conf: "El cuerpo más grande que acepta la api es 1 MiB; nginx deja
// pasar un poco más para que la api conteste request.too_large con su
// formato" (client_max_body_size 2m). Un cuerpo de 1 MiB + 1 B o de 2 MiB
// (con largo o en trozos) debe llegar a la api y volver como 400
// request.too_large en JSON, no como 413 de nginx ni 502 por cortar la
// conexión a mitad del envío. Más de 2 MiB lo corta nginx: eso no está
// especificado y solo se reporta.
func TestAdvCompose_Nginx_BodyLimit_APIAnswersTooLarge(t *testing.T) {
	needStack(t)
	const mib = 1 << 20
	expectTooLarge := func(what string, st int, h http.Header, body string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", what, err)
			return
		}
		if st != http.StatusBadRequest || errCode(body) != "request.too_large" || !strings.HasPrefix(h.Get("Content-Type"), "application/json") {
			t.Errorf("%s → %d %s %.200s; se esperaba 400 request.too_large de la api", what, st, h.Get("Content-Type"), body)
		}
	}

	st, _, body, err := postJSON(appURL, "/api/auth/signup", jsonOfSize(mib), mib)
	if err != nil || st == http.StatusRequestEntityTooLarge || errCode(body) == "request.too_large" {
		t.Errorf("1 MiB exacto → %d %v %.200s; nginx o la api lo rechazaron por tamaño", st, err, body)
	}
	st, h, body, err := postJSON(appURL, "/api/auth/signup", jsonOfSize(mib+1), mib+1)
	expectTooLarge("1 MiB + 1 B", st, h, body, err)
	for i := range 5 {
		st, h, body, err := postJSON(appURL, "/api/auth/signup", jsonOfSize(2*mib), 2*mib)
		expectTooLarge(fmt.Sprintf("2 MiB exactos (intento %d)", i+1), st, h, body, err)
	}
	st, h, body, err = postJSON(appURL, "/api/auth/signup", jsonOfSize(2*mib), -1)
	expectTooLarge("2 MiB en trozos (chunked)", st, h, body, err)

	for _, n := range []int{2*mib + 1, 3 * mib} {
		st, h, body, err := postJSON(appURL, "/api/auth/signup", jsonOfSize(n), int64(n))
		if err != nil || st != http.StatusBadRequest || errCode(body) != "request.too_large" {
			t.Logf("DUDOSO: %d B → %d %s %v (%.80s): pasado client_max_body_size el error ya no tiene el formato {\"error\":{\"code\",\"message\"}} de la API",
				n, st, h.Get("Content-Type"), err, strings.ReplaceAll(body, "\n", " "))
		}
	}
}

// Detalles de nginx que ningún documento especifica: solo se reportan.
func TestAdvCompose_Nginx_Details_Dudoso(t *testing.T) {
	needStack(t)
	st, h, _ := rawGET(t, "localhost:8088", "/api")
	if st == http.StatusMovedPermanently && !strings.Contains(h.Get("Location"), ":8088") {
		t.Logf("DUDOSO: GET /api → 301 a %q: pierde el puerto publicado (8088)", h.Get("Location"))
	}
	if s := h.Get("Server"); regexp.MustCompile(`\d`).MatchString(s) {
		t.Logf("DUDOSO: nginx anuncia su versión: Server: %s (server_tokens off la ocultaría)", s)
	}
	_, h, _ = rawGET(t, "localhost:8088", "/manifest.webmanifest")
	if ct := h.Get("Content-Type"); !strings.Contains(ct, "json") {
		t.Logf("DUDOSO: /manifest.webmanifest sale con Content-Type %q (mime.types de nginx no conoce .webmanifest; lo correcto es application/manifest+json)", ct)
	}
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, appURL+"/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	if _, h, _, err := do(req); err == nil && h.Get("Content-Encoding") == "" {
		t.Logf("DUDOSO: nginx no comprime (gzip off): index.html y los JS viajan sin comprimir")
	}
	st, h, body := rawGET(t, "localhost:8088", "/api/no-existe")
	if !strings.HasPrefix(h.Get("Content-Type"), "application/json") {
		t.Logf("DUDOSO: GET /api/no-existe → %d %s %q: una ruta /api desconocida no responde con el formato de error de la API",
			st, h.Get("Content-Type"), strings.TrimSpace(body))
	}
}

// §7.1: la api es "Sin estado". Si su contenedor se recrea y recibe otra
// IP (docker compose up tras un build, por ejemplo), nginx sigue usando la
// IP que resolvió al arrancar (proxy_pass http://api:8080 sin resolver).
// No hay un requisito escrito: solo se reporta, y al final se reinicia la
// app para dejar el entorno como estaba.
func TestAdvCompose_APIRecreatedWithNewIP_Dudoso(t *testing.T) {
	needStack(t)
	before := inspectService(t, "api")
	mustCompose(t, "stop", "api")
	grab := fmt.Sprintf("adv-entrega-ip-%d", time.Now().UnixNano())
	// Otro contenedor toma la IP que dejó la api.
	mustDocker(t, "run", "-d", "--rm", "--network", before.Network, "--name", grab,
		"-e", "DATABASE_URL=x", "-e", "PUBLIC_ORIGIN="+appOrigin, backendImage, "/app/receptor")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = docker(ctx, "rm", "-f", grab)
		_, _ = compose(ctx, "--profile", "full", "up", "-d", "--no-deps", "api")
		_, _ = compose(ctx, "--profile", "full", "restart", "app")
		waitStatus(t, appURL+"/api/auth/me", http.StatusUnauthorized, 60*time.Second)
	})
	mustCompose(t, "--profile", "full", "up", "-d", "--force-recreate", "--no-deps", "api")
	waitHealthz(t, apiURL)
	after := inspectService(t, "api")
	if after.IP == before.IP {
		t.Logf("la api volvió con la misma IP (%s): no se pudo probar", after.IP)
		return
	}
	var st int
	for range 10 {
		st, _, _, _ = get(appURL+"/api/auth/me", nil)
		if st == http.StatusUnauthorized {
			break
		}
		time.Sleep(time.Second)
	}
	if st != http.StatusUnauthorized {
		t.Logf("DUDOSO: la api se recreó con otra IP (%s → %s) y nginx siguió respondiendo %d en /api durante 10 s: "+
			"hay que reiniciar la app (nginx resuelve api solo al arrancar)", before.IP, after.IP, st)
	}
}
