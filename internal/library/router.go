package library

import (
	"net/http"

	"github.com/fremenkiel/negociant/internal/platform/middleware"
)

func NewRouter(mux *http.ServeMux, handler *Handler, middlewares ...func(http.Handler) http.Handler) {
	// Apply before the other middleware so errors and empty responses are
	// also never cached.
	middlewares = append([]func(http.Handler) http.Handler{middleware.NoStore}, middlewares...)
	mux.Handle("GET /library", middleware.ChainMiddleware(middlewares...)(http.HandlerFunc(handler.Index)))
}
