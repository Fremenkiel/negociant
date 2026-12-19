package job

import (
	"net/http"

	"github.com/fremenkiel/negociant/internal/platform/middleware"
)

func NewRouter(mux *http.ServeMux, handler *Handler, middlewares ...func(http.Handler) http.Handler) {
	// Apply before the other middleware so errors and empty responses are
	// also never cached.
	middlewares = append([]func(http.Handler) http.Handler{middleware.NoStore}, middlewares...)
	chain := middleware.ChainMiddleware(middlewares...)

	mux.Handle("GET /inbox", chain(http.HandlerFunc(handler.Index)))
	mux.Handle("GET /capture", chain(http.HandlerFunc(handler.Capture)))

	mux.Handle("POST /jobs", chain(http.HandlerFunc(handler.Create)))
	mux.Handle("GET /jobs/{id}", chain(http.HandlerFunc(handler.Show)))
	mux.Handle("POST /jobs/{id}", chain(http.HandlerFunc(handler.Save)))
	mux.Handle("GET /jobs/{id}/status", chain(http.HandlerFunc(handler.Status)))
	mux.Handle("GET /jobs/{id}/files/{file}", chain(http.HandlerFunc(handler.File)))
	mux.Handle("POST /jobs/{id}/preview", chain(http.HandlerFunc(handler.Preview)))
	mux.Handle("POST /jobs/{id}/rework", chain(http.HandlerFunc(handler.Rework)))
	mux.Handle("POST /jobs/{id}/retry", chain(http.HandlerFunc(handler.Retry)))
	mux.Handle("POST /jobs/{id}/discard", chain(http.HandlerFunc(handler.Discard)))

	mux.Handle("GET /jobs/rows/email", chain(http.HandlerFunc(handler.EmailRow)))
	mux.Handle("GET /jobs/rows/phone", chain(http.HandlerFunc(handler.PhoneRow)))
}
