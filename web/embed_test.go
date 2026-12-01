package web

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, files fstest.MapFS, base, path string) (int, string, string) {
	t.Helper()
	w := httptest.NewRecorder()
	handler(files, base, "").ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	body, _ := io.ReadAll(w.Body)
	return w.Code, string(body), w.Header().Get("Cache-Control")
}

func TestPagesGetTheAppAndAssetsTheirFile(t *testing.T) {
	files := fstest.MapFS{
		"index.html":      {Data: []byte(`<head><base href="/"><script src="./assets/app-1.js"></script></head>`)},
		"assets/app-1.js": {Data: []byte("app()")},
	}
	for _, path := range []string{"/", "/t/customers", "/t/customers/r/12", "/setup", "/index.html"} {
		code, body, cache := get(t, files, "", path)
		if code != 200 || !strings.Contains(body, `<base href="/">`) || cache != "no-cache" {
			t.Errorf("%s: %d %q %q", path, code, body, cache)
		}
	}
	if code, body, cache := get(t, files, "", "/assets/app-1.js"); code != 200 || body != "app()" || !strings.Contains(cache, "immutable") {
		t.Errorf("asset: %d %q %q", code, body, cache)
	}
	if code, _, _ := get(t, files, "", "/assets/gone-2.js"); code != 404 {
		t.Errorf("a missing asset is a 404, not the app: %d", code)
	}
}

func TestBasePathGoesIntoThePage(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte(`<base href="/">`)}}
	if _, body, _ := get(t, files, "/admin/", "/t/x"); body != `<base href="/admin/">` {
		t.Errorf("got %q", body)
	}
	if _, body, _ := get(t, files, `/a"b/`, "/"); strings.Contains(body, `a"b`) {
		t.Errorf("the base path must be escaped: %q", body)
	}
}

func TestTheLabelGoesIntoThePage(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte(`<title>Universal Admin</title><meta name="application-name" content="Universal Admin">`)}}
	w := httptest.NewRecorder()
	handler(files, "", `Agency <Admin>`).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if want := `<title>Agency &lt;Admin&gt;</title><meta name="application-name" content="Agency &lt;Admin&gt;">`; w.Body.String() != want {
		t.Errorf("got %q, want %q", w.Body.String(), want)
	}
}

func TestWithoutABuild(t *testing.T) {
	code, body, _ := get(t, fstest.MapFS{".keep": {Data: []byte("x")}}, "", "/")
	if code != 503 || !strings.Contains(body, "go generate") {
		t.Errorf("%d %q", code, body)
	}
}
