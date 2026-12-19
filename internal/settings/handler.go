package settings

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/job"
	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
	"github.com/fremenkiel/negociant/internal/usage"
)

type renderer interface {
	RenderPage(w http.ResponseWriter, page string, data any) error
	RenderFragment(w http.ResponseWriter, page, name string, data any) error
}

type service interface {
	Get() Settings
	SetModel(ctx context.Context, model string) error
}

type usageService interface {
	Today(ctx context.Context) (*usage.Summary, error)
	Price(model string) (usage.Price, bool)
}

type jobService interface {
	CountJobs(ctx context.Context, status string) (int, error)
}

type Handler struct {
	renderer	renderer
	service		service
	usage			usageService
	jobs			jobService
	library		library.CollectionService
}

func NewHandler(r renderer, s service, u usageService, j jobService, l library.CollectionService) *Handler {
	return &Handler{renderer: r, service: s, usage: u, jobs: j, library: l}
}

// GET /settings
func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, map[string]string{}, nil)
}

// POST /settings
// The form selects #main from the full page, so every response is the full page.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	errs := map[string]string{}

	if err := r.ParseForm(); err != nil {
		errs["form"] = "The form is not valid."
		h.render(w, r, http.StatusUnprocessableEntity, errs, nil)
		return
	}

	model := r.PostFormValue("model")

	err := h.service.SetModel(r.Context(), model)
	switch {
	case err == nil:
		h.render(w, r, http.StatusOK, errs, &viewmodels.Flash{
			Kind: "success",
			Message: "Settings saved. The next extraction uses " + model + ".",
		})
		return
	case errors.Is(err, ErrInvalidModel):
		errs["model"] = "Choose one of the models in the list."
	default:
		logger.LogError(
			"settings/handler",
			"error returned while saving the settings",
			slog.Any("error", err),
			)
		errs["form"] = "The settings could not be saved. Try again."
	}

	h.render(w, r, http.StatusUnprocessableEntity, errs, nil)
}

// Renders the full page. The toast comes from .Flash on a normal request,
// and from the "toast" fragment on an htmx request, because htmx only swaps #main.
func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, errs map[string]string, flash *viewmodels.Flash) {
	ctx := r.Context()

	summary, err := h.usage.Today(ctx)
	if err != nil {
		h.writeError(w, err)
		return
	}

	viewData := h.getViewData(h.reviewCount(ctx), summary, errs)
	viewData.Nav.Collections = library.GetNavViewData(ctx, h.library)

	isHtmx := r.Header.Get("HX-Request") == "true"
	if !isHtmx {
		viewData.Flash = flash
	}

	// A status other than 200 must be sent before the body.
	// The 200 is left to the renderer, so a failed render can still send a 500.
	if status != http.StatusOK {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
	}

	if err := h.renderer.RenderPage(w, "settings", viewData); err != nil {
		h.logRenderError(err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	if isHtmx && flash != nil {
		if err := h.renderer.RenderFragment(w, "settings", "toast", flash); err != nil {
			h.logRenderError(err)
		}
	}
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	logger.LogError(
		"settings/handler",
		"error returned while getting the usage",
		slog.Any("error", err),
		)

	w.WriteHeader(http.StatusInternalServerError)

	if err := h.renderer.RenderFragment(w, "settings", "error", &viewmodels.Error{
		Code: "INTERNAL_SERVER_ERROR",
		Message: "An error returned while getting the settings",
		Help: "Try to refresh the page",
	}); err != nil {
		h.logRenderError(err)
	}
}

func (h *Handler) logRenderError(err error) {
	logger.LogError(
		"settings/handler",
		"error returned while rendering",
		slog.Any("error", err),
		)
}

// The number for the review badge. An error is logged and gives 0,
// because the badge must not stop the page.
func (h *Handler) reviewCount(ctx context.Context) int {
	count, err := h.jobs.CountJobs(ctx, job.StatusReview)
	if err != nil {
		logger.LogError(
			"settings/handler",
			"error returned while counting jobs",
			slog.Any("error", err),
			)
	}

	return count
}

// The prompt and the schema share one version. See contact/prompt.go.
func (h *Handler) getViewData(reviewCount int, summary *usage.Summary, errs map[string]string) *viewmodels.SettingsPage {
	s := h.service.Get()

	viewData := viewmodels.SettingsPage{
		Layout: viewmodels.Layout{
			Page: viewmodels.Page{Title: "Settings"},
			Nav: viewmodels.Nav{Active: "settings", ReviewCount: reviewCount},
		},
		Settings: viewmodels.Settings{
			Model: s.Model,
			PromptVersion: contact.ExtractPromptVersion,
			SchemaVersion: contact.ExtractPromptVersion,
			Provider: s.Provider,
			Models: make([]viewmodels.ModelOption, len(s.Models)),
		},
		Usage: job.GetUsageViewData(summary),
		Errors: errs,
	}

	for i, model := range s.Models {
		viewData.Settings.Models[i] = viewmodels.ModelOption{
			Name: model,
			Price: h.formatPrice(model),
		}
	}

	return &viewData
}

func (h *Handler) formatPrice(model string) string {
	price, ok := h.usage.Price(model)
	if !ok {
		return "No price in LLM_PRICES"
	}

	return fmt.Sprintf("$%.2f in · $%.2f out per 1M tokens", price.Input, price.Output)
}
