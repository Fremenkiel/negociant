package overview

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/fremenkiel/negociant/internal/job"
	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/ui"
	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
	"github.com/fremenkiel/negociant/internal/usage"
)

// The number of jobs that the overview shows under recent activity.
const recentLimit = 5

type renderer interface {
	RenderPage(w http.ResponseWriter, page string, data any) error
	RenderFragment(w http.ResponseWriter, page, name string, data any) error
}

type service interface {
	GetRecentJobs(ctx context.Context, size int) ([]job.Job, error)
	CountJobs(ctx context.Context, status string) (int, error)
	CountJobsToday(ctx context.Context) (int, error)
}

type usageSummary interface {
	Today(ctx context.Context) (*usage.Summary, error)
}

type Handler struct {
	renderer	renderer
	service		service
	usage			usageSummary
	library		library.CollectionService
}

func NewHandler(r renderer, s service, u usageSummary, l library.CollectionService) *Handler {
	return &Handler{renderer: r, service: s, usage: u, library: l}
}

func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	jobs, err := h.service.GetRecentJobs(ctx, recentLimit)
	if err != nil {
		h.writeError(w, err, "error returned while getting jobs")
		return
	}

	reviewCount, err := h.service.CountJobs(ctx, job.StatusReview)
	if err != nil {
		h.writeError(w, err, "error returned while counting jobs")
		return
	}

	todayCount, err := h.service.CountJobsToday(ctx)
	if err != nil {
		h.writeError(w, err, "error returned while counting jobs")
		return
	}

	summary, err := h.usage.Today(ctx)
	if err != nil {
		h.writeError(w, err, "error returned while getting the usage")
		return
	}

	if err := ctx.Err(); err != nil {
		logger.LogError(
			"overview/handler",
			"context error",
			slog.Any("error", err),
			)
		w.WriteHeader(http.StatusRequestTimeout)
		return
	}

	// The stats show the counts of the collections, so the fragment needs them too.
	collections := library.GetNavViewData(ctx, h.library)

	viewData := h.getViewData(reviewCount, todayCount, jobs, summary, collections)

	if ui.IsFragment(r) {
		err = h.renderer.RenderFragment(w, "overview", "stats", viewData.Stats)
	} else {
		err = h.renderer.RenderPage(w, "overview", viewData)
	}

	if err != nil {
		logger.LogError(
			"overview/handler",
			"error returned while rendering",
			slog.Any("error", err),
			)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func (h *Handler) writeError(w http.ResponseWriter, err error, message string) {
	logger.LogError(
		"overview/handler",
		message,
		slog.Any("error", err),
		)

	w.WriteHeader(http.StatusInternalServerError)

	if err := h.renderer.RenderFragment(w, "overview", "error", &viewmodels.Error{
		Code: "INTERNAL_SERVER_ERROR",
		Message: "An error returned while getting the overview",
		Help: "Try to refresh the page",
	}); err != nil {
		logger.LogError(
			"overview/handler",
			"error returned while rendering",
			slog.Any("error", err),
			)
	}
}

func (h *Handler) getViewData(reviewCount, todayCount int, jobs []job.Job, summary *usage.Summary, collections []viewmodels.Collection) *viewmodels.Overview {
	viewData := viewmodels.Overview{
		Layout: viewmodels.Layout{
			Page: viewmodels.Page{Title: "Overview"},
			Nav: viewmodels.Nav{
				Active: "overview",
				ReviewCount: reviewCount,
				Collections: collections,
			},
		},
		Stats: viewmodels.Stats{
			ToReview: reviewCount,
			Contacts: countOf(collections, library.KeyContacts),
			Products: countOf(collections, library.KeyProducts),
			JobsToday: todayCount,
		},
		Jobs: make([]viewmodels.Job, len(jobs)),
		Usage: job.GetUsageViewData(summary),
	}

	for i := range jobs {
		viewData.Jobs[i] = h.getJobViewData(&jobs[i])
	}

	return &viewData
}

func (h *Handler) getJobViewData(j *job.Job) viewmodels.Job {
	return viewmodels.Job{
		ID: j.ID,
		Title: j.Title(),
		FileName: j.FileName,
		FileType: j.FileType,
		Kind: j.Kind,
		Status: j.Status,
		CreatedAt: job.FormatTime(time.Unix(j.CreatedAt, 0), time.Now()),
		Error: j.Error,
	}
}

func countOf(collections []viewmodels.Collection, key string) int {
	for _, c := range collections {
		if c.Key == key {
			return c.Count
		}
	}

	return 0
}
