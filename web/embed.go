// Package web holds the built Vue app (web/dist), embedded into the binary.
// `go generate ./web` builds it; run that before `go build`.
package web

//go:generate npm ci
//go:generate npm run build

import (
	"bytes"
	"embed"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode"

	"github.com/technoprodev/universal-admin/internal/pagebase"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the app. Pages have clean paths (/t/customers): a path that
// is a file is served as it is, and any other path gets the app, which then
// shows the page. basePath ("/" when empty) is written into the app's
// <base href>, so links and assets work behind a proxy at a sub-path, and
// label (the config's) into its title, so the first paint names the app.
// Assets have content hashes in their names and are cached for good; the
// app's page is never cached, so a new release shows up on the next load.
func Handler(basePath, label string) http.Handler {
	files, _ := fs.Sub(dist, "dist")
	return handler(files, basePath, label)
}

// iconLetter is the first letter of the admin's name, ready to go inside
// the tab icon's SVG data URL: "A" for "Agency Admin".
func iconLetter(label string) string {
	for _, r := range label {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return url.PathEscape(html.EscapeString(string(unicode.ToUpper(r))))
		}
	}
	return "U"
}

func handler(files fs.FS, basePath, label string) http.Handler {
	if basePath == "" {
		basePath = "/"
	}
	page, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("The web app isn't built into this binary. Run `go generate ./web`, then build again. The API is at /api/.\n"))
		})
	}
	if label != "" && label != "Universal Admin" {
		l := []byte(html.EscapeString(label))
		page = bytes.Replace(page, []byte(`<title>Universal Admin</title>`), append(append([]byte(`<title>`), l...), `</title>`...), 1)
		page = bytes.Replace(page, []byte(`<meta name="application-name" content="Universal Admin">`), append(append([]byte(`<meta name="application-name" content="`), l...), `">`...), 1)
		page = bytes.Replace(page, []byte(`%3EU%3C/text%3E`), []byte(`%3E`+iconLetter(label)+`%3C/text%3E`), 1)
	}
	withBase := func(base string) []byte {
		return bytes.Replace(page, []byte(`<base href="/">`), []byte(`<base href="`+html.EscapeString(base)+`">`), 1)
	}
	defaultPage := withBase(basePath)

	fileServer := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if info, err := fs.Stat(files, name); err == nil && !info.IsDir() && name != "index.html" {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		if path.Ext(name) != "" && name != "index.html" {
			http.NotFound(w, r) // a missing asset, not a page
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		if base, ok := pagebase.From(r); ok {
			w.Write(withBase(base))
			return
		}
		w.Write(defaultPage)
	})
}
