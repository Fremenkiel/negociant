package contact

import (
	"net/http"

	"github.com/fremenkiel/negociant/internal/platform/middleware"
)

func NewRouter(mux *http.ServeMux, handler *Handler, middlewares ...func(http.Handler) http.Handler) {
	// Apply before the other middleware so errors and empty responses are
	// also never cached.
	middlewares = append([]func(http.Handler) http.Handler{middleware.NoStore}, middlewares...)
	chain := middleware.ChainMiddleware(middlewares...)

	mux.Handle("GET /contacts", chain(http.HandlerFunc(handler.Index)))
	mux.Handle("GET /contacts/{id}", chain(http.HandlerFunc(handler.Show)))
}
