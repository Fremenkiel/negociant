package contact

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/ui"
	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
)

type renderer interface {
	RenderPage(w http.ResponseWriter, page string, data any) error
	RenderFragment(w http.ResponseWriter, page, name string, data any) error
}

type service interface {
	Search(ctx context.Context, query string) ([]Contact, error)
	List(ctx context.Context) ([]Contact, int, error)
	Get(ctx context.Context, id string) (Contact, error)
}

type Handler struct {
	renderer	renderer
	service		service
	library		library.CollectionService
}

func NewHandler(r renderer, s service, l library.CollectionService) *Handler {
	return &Handler{renderer: r, service: s, library: l}
}

// GET /contacts
// Without a search, the page shows the newest contacts.
func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	var contacts []Contact
	var total int
	var err error

	if query == "" {
		contacts, total, err = h.service.List(ctx)
	} else {
		contacts, err = h.service.Search(ctx, query)
		total = len(contacts)
	}

	if err != nil {
		h.writeError(w, "contacts", err, "An error returned while getting contacts")
		return
	}

	if err := ctx.Err(); err != nil {
		h.writeContextError(w, err)
		return
	}

	viewData := h.getListViewData(query, total, contacts)

	if ui.IsFragment(r) {
		err = h.renderer.RenderFragment(w, "contacts", "contact-list", viewData)
	} else {
		viewData.Nav.Collections = library.GetNavViewData(ctx, h.library)
		err = h.renderer.RenderPage(w, "contacts", viewData)
	}

	if err != nil {
		h.logRenderError(w, err)
	}
}

// GET /contacts/{id}
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	contact, err := h.service.Get(ctx, "people/" + r.PathValue("id"))
	if err != nil {
		h.writeError(w, "contact", err, "An error returned while getting the contact")
		return
	}

	if err := ctx.Err(); err != nil {
		h.writeContextError(w, err)
		return
	}

	viewData := h.getPageViewData(&contact)
	viewData.Nav.Collections = library.GetNavViewData(ctx, h.library)

	if err := h.renderer.RenderPage(w, "contact", viewData); err != nil {
		h.logRenderError(w, err)
	}
}

func (h *Handler) writeError(w http.ResponseWriter, page string, err error, message string) {
	logger.LogError(
		"contact/handler",
		message,
		slog.Any("error", err),
		)

	w.WriteHeader(http.StatusInternalServerError)

	if err := h.renderer.RenderFragment(w, page, "error", &viewmodels.Error{
		Code: "INTERNAL_SERVER_ERROR",
		Message: message,
		Help: "Try again, or reconnect the Google account",
	}); err != nil {
		logger.LogError(
			"contact/handler",
			"error returned while rendering",
			slog.Any("error", err),
			)
	}
}

func (h *Handler) writeContextError(w http.ResponseWriter, err error) {
	logger.LogError(
		"contact/handler",
		"context error",
		slog.Any("error", err),
		)
	w.WriteHeader(http.StatusRequestTimeout)
}

func (h *Handler) logRenderError(w http.ResponseWriter, err error) {
	logger.LogError(
		"contact/handler",
		"error returned while rendering",
		slog.Any("error", err),
		)
	w.WriteHeader(http.StatusInternalServerError)
}

func (h *Handler) getLayoutViewData(title string) viewmodels.Layout {
	return viewmodels.Layout{
		Page: viewmodels.Page{Title: title},
		Nav: viewmodels.Nav{Active: "library", Collection: library.KeyContacts},
	}
}

func (h *Handler) getListViewData(query string, total int, contacts []Contact) *viewmodels.Contacts {
	viewData := viewmodels.Contacts{
		Layout: h.getLayoutViewData("Contacts"),
		Query: query,
		Total: total,
		Contacts: make([]viewmodels.Contact, len(contacts)),
	}

	for i := range contacts {
		viewData.Contacts[i] = h.getContactViewData(&contacts[i])
	}

	return &viewData
}

func (h *Handler) getPageViewData(c *Contact) *viewmodels.ContactPage {
	id := strings.TrimPrefix(c.ID, "people/")

	return &viewmodels.ContactPage{
		Layout: h.getLayoutViewData(c.Name()),
		Contact: viewmodels.ContactDetail{
			ID: id,
			Name: c.Name(),
			Initials: initials(c.FirstName, c.LastName),
			Company: c.Company,
			JobTitle: c.JobTitle,
			Emails: c.Emails,
			PhoneNumbers: c.PhoneNumbers,
			Website: c.Website,
			Address: c.Address,
			Notes: c.Notes,
			GoogleURL: "https://contacts.google.com/person/" + id,
		},
	}
}

func (h *Handler) getContactViewData(c *Contact) viewmodels.Contact {
	var phone string
	if len(c.PhoneNumbers) > 0 {
		phone = c.PhoneNumbers[0]
	}

	return viewmodels.Contact{
		ID: strings.TrimPrefix(c.ID, "people/"),
		Name: c.Name(),
		Initials: initials(c.FirstName, c.LastName),
		Company: c.Company,
		JobTitle: c.JobTitle,
		Email: c.Email(),
		Phone: phone,
	}
}

func initials(names ...string) string {
	var out string
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			out += strings.ToUpper(string([]rune(name)[0]))
		}
	}

	return out
}
