package adversarial_test

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
)

var pages = map[string]string{
	"/":                     "Crear cuenta gratis",
	"/privacidad":           "Política de privacidad",
	"/terminos":             "Términos y condiciones",
	"/eliminacion-de-datos": "Eliminación de datos",
}

// Cada página, y también el 404, lleva las cabeceras de seguridad, se sirve
// como HTML en UTF-8 y no revela la versión de nginx.
func TestAdvLanding_Nginx_SecurityHeadersOnEveryResponse(t *testing.T) {
	addr := needLanding(t)
	paths := []string{"/", "/privacidad", "/terminos", "/eliminacion-de-datos", "/no-existe", "/assets/no-existe.css"}
	for _, p := range paths {
		st, h, _ := raw(t, addr, "GET", p)
		csp := h.Get("Content-Security-Policy")
		for _, d := range []string{"default-src 'none'", "frame-ancestors 'none'", "base-uri 'none'", "form-action 'none'"} {
			if !strings.Contains(csp, d) {
				t.Errorf("GET %s → %d: la CSP no tiene %q: %q", p, st, d, csp)
			}
		}
		if strings.Contains(csp, "script-src") || strings.Contains(csp, "unsafe-") {
			t.Errorf("GET %s: la CSP abre scripts o unsafe-*: %q", p, csp)
		}
		if h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("GET %s: sin X-Content-Type-Options: nosniff", p)
		}
		if h.Get("Referrer-Policy") == "" {
			t.Errorf("GET %s: sin Referrer-Policy", p)
		}
	}
}

func TestAdvLanding_Nginx_DoesNotRevealItsVersion(t *testing.T) {
	addr := needLanding(t)
	for _, p := range []string{"/", "/no-existe"} {
		_, h, body := raw(t, addr, "GET", p)
		if regexp.MustCompile(`nginx/\d`).MatchString(h.Get("Server") + body) {
			t.Errorf("GET %s revela la versión: Server=%q, cuerpo=%.120q (falta server_tokens off)", p, h.Get("Server"), body)
		}
	}
}

func TestAdvLanding_Nginx_PagesAreHTMLInUTF8(t *testing.T) {
	addr := needLanding(t)
	for p, want := range pages {
		st, h, body := raw(t, addr, "GET", p)
		if st != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("GET %s → %d, sin %q", p, st, want)
		}
		ct := strings.ToLower(h.Get("Content-Type"))
		if !strings.HasPrefix(ct, "text/html") {
			t.Errorf("GET %s: Content-Type = %q (el navegador lo descargaría)", p, ct)
		}
		if !strings.Contains(body, `<meta charSet="utf-8"/>`) && !strings.Contains(ct, "utf-8") {
			t.Errorf("GET %s: ni la cabecera ni el HTML dicen UTF-8", p)
		}
		if strings.Contains(strings.ToLower(body), "<script") {
			t.Errorf("GET %s lleva <script>", p)
		}
		if cc := h.Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
			t.Errorf("GET %s: Cache-Control = %q: una página vieja quedaría guardada con precios viejos", p, cc)
		}
	}
}

// Nada fuera de dist: ni con "..", ni codificado, ni los restos del build
// (dist-ssr, .vite/manifest.json), ni la config.
func TestAdvLanding_Nginx_DoesNotServeFilesOutsideDist(t *testing.T) {
	addr := needLanding(t)
	leaks := []string{"root:x:0:0", "try_files", "add_header", `"devDependencies"`, "renderPage", "landing.css\":", "[core]"}
	for _, p := range []string{
		"/../etc/passwd", "/%2e%2e/%2e%2e/etc/passwd", "/..%2f..%2fetc%2fpasswd", "/assets/../../etc/passwd",
		"/assets/%2e%2e/%2e%2e/etc/passwd", "//etc/passwd", "/etc/nginx/conf.d/default.conf",
		"/../etc/nginx/conf.d/default.conf", "/.vite/manifest.json", "/dist-ssr/render.js", "/render.js",
		"/package.json", "/nginx.conf", "/Dockerfile", "/.git/config", "/%00", "/privacidad%00.html",
		"/privacidad%2ehtml/../../../etc/passwd",
	} {
		st, _, body := raw(t, addr, "GET", p)
		for _, l := range leaks {
			if strings.Contains(body, l) {
				t.Errorf("GET %s → %d expuso %q:\n%.300s", p, st, l, body)
			}
		}
		if st != http.StatusBadRequest && st != http.StatusNotFound {
			t.Errorf("GET %s → %d, se esperaba 400 o 404", p, st)
		}
	}
}

// Rutas raras de páginas que sí existen: ninguna da 500, ninguna lista un
// directorio, y ninguna redirección pierde el puerto (Location absoluta con
// el puerto 80 de adentro del contenedor).
func TestAdvLanding_Nginx_OddPaths(t *testing.T) {
	addr := needLanding(t)
	for _, c := range []struct {
		path string
		ok   []int
	}{
		{"/privacidad/", []int{200, 301, 308, 404}},
		{"/privacidad.html", []int{200, 301, 308, 404}},
		{"/%70rivacidad", []int{200}},
		{"/privacidad?x=%3Cscript%3E", []int{200}},
		{"/PRIVACIDAD", []int{404}},
		{"/index.html", []int{200, 301, 308}},
		{"/index", []int{200, 301, 308, 404}},
		{"/assets", []int{301, 308, 404}},
		{"/assets/", []int{404}},
		{"/favicon.png", []int{200}},
		{"/no-existe/", []int{404}},
	} {
		st, h, body := raw(t, addr, "GET", c.path)
		if !containsInt(c.ok, st) {
			t.Errorf("GET %s → %d, se esperaba uno de %v", c.path, st, c.ok)
		}
		if strings.Contains(body, "Index of /") {
			t.Errorf("GET %s lista un directorio", c.path)
		}
		if strings.Contains(body, "<script") {
			t.Errorf("GET %s refleja <script>", c.path)
		}
		if loc := h.Get("Location"); loc != "" && strings.HasPrefix(loc, "http") && !strings.Contains(loc, addr) {
			t.Errorf("GET %s → %d Location %q: pierde el host:puerto de afuera (%s)", c.path, st, loc, addr)
		}
	}
}

// "Dudoso": /privacidad/ (con barra) es lo que mucha gente escribe o pega.
// Hoy es un 404. No es un error del criterio, pero conviene saberlo.
func TestAdvLanding_Nginx_TrailingSlash_Dudoso(t *testing.T) {
	addr := needLanding(t)
	for _, p := range []string{"/privacidad/", "/terminos/", "/eliminacion-de-datos/"} {
		st, h, _ := raw(t, addr, "GET", p)
		t.Logf("GET %s → %d %s", p, st, h.Get("Location"))
	}
	st, _, _ := raw(t, addr, "GET", "/privacidad.html")
	t.Logf("GET /privacidad.html → %d (misma página en dos direcciones, sin <link rel=canonical>)", st)
}

// Solo GET y HEAD: el resto es 405 (o 400/501), nunca 200 ni 500.
func TestAdvLanding_Nginx_OnlyGETAndHEAD(t *testing.T) {
	addr := needLanding(t)
	st, h, body := raw(t, addr, "HEAD", "/privacidad")
	if st != http.StatusOK || body != "" || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Errorf("HEAD /privacidad → %d %q, cuerpo de %d bytes", st, h.Get("Content-Type"), len(body))
	}
	for _, m := range []string{"POST", "PUT", "DELETE", "PATCH", "OPTIONS", "TRACE", "PROPFIND", "FOO"} {
		for _, p := range []string{"/", "/privacidad", "/assets/no-existe.css"} {
			st, _, body := raw(t, addr, m, p, "Content-Length: 0")
			if st == http.StatusOK || st >= 500 && st != http.StatusNotImplemented {
				t.Errorf("%s %s → %d: %.120s", m, p, st, body)
			}
		}
	}
}

// Una URL o una cabecera enormes: 414/400/431, nunca 500 ni que se caiga.
func TestAdvLanding_Nginx_HugeRequests(t *testing.T) {
	addr := needLanding(t)
	st, _, _ := raw(t, addr, "GET", "/"+strings.Repeat("a", 64*1024))
	if st < 400 || st >= 500 {
		t.Errorf("URL de 64 KB → %d", st)
	}
	st, _, _ = raw(t, addr, "GET", "/", "X-Grande: "+strings.Repeat("b", 64*1024))
	if st < 400 || st >= 500 {
		t.Errorf("cabecera de 64 KB → %d", st)
	}
	if st, _, _ := raw(t, addr, "GET", "/"); st != http.StatusOK {
		t.Errorf("después de las peticiones enormes, / → %d", st)
	}
}

// Los archivos con hash se guardan mucho tiempo; un 404 bajo /assets/ no.
func TestAdvLanding_Nginx_AssetsCache(t *testing.T) {
	addr := needLanding(t)
	_, _, body := raw(t, addr, "GET", "/")
	m := regexp.MustCompile(`href="(/assets/[^"]+\.css)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("la landing no enlaza su CSS")
	}
	st, h, css := raw(t, addr, "GET", m[1])
	if st != 200 || !strings.HasPrefix(h.Get("Content-Type"), "text/css") || !strings.Contains(h.Get("Cache-Control"), "max-age=") {
		t.Errorf("GET %s → %d %q Cache-Control %q", m[1], st, h.Get("Content-Type"), h.Get("Cache-Control"))
	}
	if strings.Contains(css, "url(data:") {
		t.Errorf("el CSS usa data: URLs, que la CSP (img-src/font-src 'self') bloquea")
	}
	for _, f := range regexp.MustCompile(`url\((/assets/[^)]+)\)`).FindAllStringSubmatch(css, -1) {
		if st, _, _ := raw(t, addr, "GET", f[1]); st != 200 {
			t.Errorf("el CSS pide %s → %d", f[1], st)
		}
	}
	_, h, _ = raw(t, addr, "GET", "/assets/no-existe-123.css")
	if strings.Contains(h.Get("Cache-Control"), "max-age=315") {
		t.Errorf("un 404 de /assets/ se guarda para siempre: %q", h.Get("Cache-Control"))
	}
}

// La imagen solo trae el HTML estático: ni JavaScript, ni el build SSR, ni
// node_modules, ni el código fuente.
func TestAdvLanding_Image_ServesOnlyStaticFiles(t *testing.T) {
	needLanding(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := command(ctx, "docker", "run", "--rm", "--entrypoint", "find", "wacrm-landing:local", "/usr/share/nginx/html", "/src", "-mindepth", "1")
	var bad []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		switch {
		case l == "", strings.HasPrefix(l, "find: /src"): // /src no existe: bien
		case strings.HasSuffix(l, "/50x.html"): // la página de ejemplo de la imagen de nginx
			bad = append(bad, l)
		case strings.HasPrefix(l, "/usr/share/nginx/html/") &&
			regexp.MustCompile(`^/usr/share/nginx/html/(assets/?|[a-z0-9-]+\.(html|png)|assets/[\w.-]+\.(css|woff2?))$`).MatchString(l):
		default:
			bad = append(bad, l)
		}
	}
	if len(bad) > 0 {
		t.Errorf("la imagen trae archivos que no son de la landing estática (%v):\n%s", err, strings.Join(bad, "\n"))
	}
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
