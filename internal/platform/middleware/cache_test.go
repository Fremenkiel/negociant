package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestCacheStatic(t *testing.T) {
	files := fstest.MapFS{
		"index.html":        {Data: []byte("loading")},
		"styles/style.css":  {Data: []byte("body {}")},
		"scripts/app.js":    {Data: []byte("void 0")},
		"images/icon.svg":   {Data: []byte("<svg/>")},
		"files/example.sql": {Data: []byte("select 1;")},
		"robots.txt":        {Data: []byte("User-agent: *")},
	}
	handler := CacheStatic(http.FileServer(http.FS(files)))
	for _, path := range []string{"/", "/styles/style.css", "/scripts/app.js", "/images/icon.svg", "/files/example.sql", "/robots.txt", "/missing"} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(method+path, func(t *testing.T) {
				rr := httptest.NewRecorder()
				handler.ServeHTTP(rr, httptest.NewRequest(method, path, nil))
				wantStatus, wantCache := http.StatusOK, "public, max-age=300, s-maxage=86400"
				if path == "/missing" {
					wantStatus, wantCache = http.StatusNotFound, "no-store"
				}
				if rr.Code != wantStatus || rr.Header().Get("Cache-Control") != wantCache {
					t.Fatalf("status=%d cache=%q; want %d %q", rr.Code, rr.Header().Get("Cache-Control"), wantStatus, wantCache)
				}
			})
		}
	}
}

func TestNoStore(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNoContent, http.StatusNotAcceptable, http.StatusInternalServerError} {
		rr := httptest.NewRecorder()
		handler := NoStore(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/page", nil))
		if rr.Code != status || rr.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d cache=%q", rr.Code, rr.Header().Get("Cache-Control"))
		}
	}
}
