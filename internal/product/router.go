package product

import (
	"net/http"

	"github.com/fremenkiel/negociant/internal/platform/middleware"
)

func NewRouter(mux *http.ServeMux, handler *Handler, middlewares ...func(http.Handler) http.Handler) {
	// Apply before the other middleware so errors and empty responses are
	// also never cached.
	middlewares = append([]func(http.Handler) http.Handler{middleware.NoStore}, middlewares...)
	chain := middleware.ChainMiddleware(middlewares...)

	mux.Handle("GET /catalogue", chain(http.HandlerFunc(handler.Index)))
	mux.Handle("GET /catalogue/{id}", chain(http.HandlerFunc(handler.Show)))
	mux.Handle("POST /catalogue/tastings/{id}", chain(http.HandlerFunc(handler.UpdateTasting)))
	mux.Handle("GET /catalogue/tastings/{id}/image", chain(http.HandlerFunc(handler.TastingImage)))
	mux.Handle("GET /catalogue/merges", chain(http.HandlerFunc(handler.Merges)))
	mux.Handle("POST /catalogue/merges/{id}", chain(http.HandlerFunc(handler.Merge)))
	mux.Handle("POST /catalogue/merges/{id}/dismiss", chain(http.HandlerFunc(handler.Dismiss)))
}
