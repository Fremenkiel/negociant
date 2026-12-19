package library

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
)

type renderer interface {
	RenderPage(w http.ResponseWriter, page string, data any) error
	RenderFragment(w http.ResponseWriter, page, name string, data any) error
}

// Every page shows the collections in the sidebar,
// so the other handlers use this interface too.
type CollectionService interface {
	Collections(ctx context.Context) ([]Collection, error)
}

type jobService interface {
	CountJobs(ctx context.Context, status string) (int, error)
}

type Handler struct {
	renderer	renderer
	service		CollectionService
	jobs			jobService
}

func NewHandler(r renderer, s CollectionService, j jobService) *Handler {
	return &Handler{renderer: r, service: s, jobs: j}
}

// GET /library
func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	collections, err := h.service.Collections(ctx)
	if err != nil {
		logger.LogError(
			"library/handler",
			"error returned while getting the collections",
			slog.Any("error", err),
			)

		w.WriteHeader(http.StatusInternalServerError)

		if err := h.renderer.RenderFragment(w, "library", "error", &viewmodels.Error{
			Code: "INTERNAL_SERVER_ERROR",
			Message: "An error returned while getting the library",
			Help: "Try again, or reconnect the Google account",
		}); err != nil {
			logger.LogError(
				"library/handler",
				"error returned while rendering",
				slog.Any("error", err),
				)
		}
		return
	}

	// The badge must not stop the page, so an error only gives 0.
	reviewCount, err := h.jobs.CountJobs(ctx, "review")
	if err != nil {
		logger.LogError(
			"library/handler",
			"error returned while counting jobs",
			slog.Any("error", err),
			)
	}

	if err := ctx.Err(); err != nil {
		logger.LogError(
			"library/handler",
			"context error",
			slog.Any("error", err),
			)
		w.WriteHeader(http.StatusRequestTimeout)
		return
	}

	if err := h.renderer.RenderPage(w, "library", h.getViewData(reviewCount, collections)); err != nil {
		logger.LogError(
			"library/handler",
			"error returned while rendering",
			slog.Any("error", err),
			)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func (h *Handler) getViewData(reviewCount int, collections []Collection) *viewmodels.Library {
	viewCollections := getCollectionsViewData(collections)

	return &viewmodels.Library{
		Layout: viewmodels.Layout{
			Page: viewmodels.Page{Title: "Library"},
			Nav: viewmodels.Nav{
				Active: "library",
				ReviewCount: reviewCount,
				Collections: viewCollections,
			},
		},
		Collections: viewCollections,
	}
}

// The collections for the sidebar of every page.
// An error is logged and gives no collections, because the sidebar must not stop the page.
func GetNavViewData(ctx context.Context, s CollectionService) []viewmodels.Collection {
	collections, err := s.Collections(ctx)
	if err != nil {
		logger.LogError(
			"library/handler",
			"error returned while getting the collections",
			slog.Any("error", err),
			)
	}

	return getCollectionsViewData(collections)
}

func getCollectionsViewData(collections []Collection) []viewmodels.Collection {
	viewData := make([]viewmodels.Collection, len(collections))

	for i, c := range collections {
		viewData[i] = viewmodels.Collection{
			Key: c.Key,
			Label: c.Label,
			Description: c.Description,
			Href: c.Href,
			Count: c.Count,
		}
	}

	return viewData
}
