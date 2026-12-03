//go:build js && wasm

// Command try is Universal Admin built for the browser, for
// universaladmin.dev/try: the visitor's SQLite file opens in the page and
// nothing leaves their computer.
//
// The page (try/index.html) loads SQLite's WebAssembly build, opens the file
// at globalThis.uaDB, then starts this program with the file's name as its
// one argument. It answers with globalThis.uaReady(), after which
// globalThis.uaServe(method, url, headers, body) runs one request through the
// same API and pages as the program and resolves to {status, headers, body}.
// A service worker sends the app's requests (in an iframe at /try/app/) here.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"syscall/js"

	"github.com/technoprodev/universal-admin/internal/api"
	"github.com/technoprodev/universal-admin/internal/config"
	"github.com/technoprodev/universal-admin/internal/workspace"
	"github.com/technoprodev/universal-admin/web"
)

// version is set at build time, as for the program.
var version = "dev"

func main() {
	name := "database.db"
	if len(os.Args) > 1 && os.Args[1] != "" {
		name = os.Args[1]
	}
	handler, err := start(name)
	if err != nil {
		js.Global().Call("uaFailed", err.Error())
		return
	}
	js.Global().Set("uaServe", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return serve(handler, args)
	}))
	js.Global().Call("uaReady")
	select {} // keep serving
}

// start builds the admin around the open database, with no config: the
// file's name is its label, and queries may change data, since it's the
// visitor's own copy.
func start(file string) (http.Handler, error) {
	label, _ := json.Marshal(strings.TrimSuffix(file, ".db"))
	dbName := regexp.MustCompile(`[^A-Za-z0-9_]+`).ReplaceAllString(strings.TrimSuffix(file, ".db"), "_")
	if dbName == "" || dbName == "_" {
		dbName = "database"
	}
	cfg, err := config.Parse([]byte(fmt.Sprintf("label: %s\nconnect: sqlite:./%s.db\nbase_path: /try/app/\nquery: write\n", label, dbName)))
	if err != nil {
		return nil, err
	}
	accounts, err := workspace.New(context.Background(), cfg)
	if err != nil {
		return nil, err
	}
	api.Version = version
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return api.New(cfg, accounts, web.Handler(cfg.BasePath, cfg.AppLabel()), nil, log), nil
}

// serve runs one request and returns a Promise of its response. The path
// arrives without /try/app (as a proxy at a sub-path would send it), and
// addressed to this machine, which is what it is.
func serve(h http.Handler, args []js.Value) any {
	method, target, headers, body := args[0].String(), args[1].String(), args[2], args[3]
	var raw []byte
	if body.Truthy() {
		raw = make([]byte, body.Get("length").Int())
		js.CopyBytesToGo(raw, body)
	}
	promise := js.Global().Get("Promise")
	return promise.New(js.FuncOf(func(_ js.Value, pargs []js.Value) any {
		resolve := pargs[0]
		go func() {
			req := httptest.NewRequest(method, target, bytes.NewReader(raw))
			req.Host = "127.0.0.1"
			req.RemoteAddr = "127.0.0.1:1"
			keys := js.Global().Get("Object").Call("keys", headers)
			for i := 0; i < keys.Length(); i++ {
				k := keys.Index(i).String()
				switch strings.ToLower(k) {
				case "host", "origin", "referer":
					continue
				}
				req.Header.Set(k, headers.Get(k).String())
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			res := rec.Result()
			out := js.Global().Get("Object").New()
			out.Set("status", res.StatusCode)
			hs := js.Global().Get("Object").New()
			for k, v := range res.Header {
				hs.Set(k, strings.Join(v, ", "))
			}
			out.Set("headers", hs)
			b := rec.Body.Bytes()
			arr := js.Global().Get("Uint8Array").New(len(b))
			js.CopyBytesToJS(arr, b)
			out.Set("body", arr)
			resolve.Invoke(out)
		}()
		return nil
	}))
}
