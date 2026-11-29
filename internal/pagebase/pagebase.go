// Package pagebase carries the app's base path for one request, from the
// API server (which knows the database a path is for) to the page handler
// (which writes it into the app's <base href>).
package pagebase

import (
	"context"
	"net/http"
)

type key struct{}

// With serves the app for this request with base as its base path.
func With(r *http.Request, base string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), key{}, base))
}

// From is the base path set for this request, if any.
func From(r *http.Request) (string, bool) {
	b, ok := r.Context().Value(key{}).(string)
	return b, ok
}
