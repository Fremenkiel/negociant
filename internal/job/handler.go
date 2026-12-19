package job

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/fremenkiel/negociant/internal/document"
	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/ui"
	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
	"github.com/fremenkiel/negociant/internal/usage"
)

type renderer interface {
	RenderPage(w http.ResponseWriter, page string, data any) error
	RenderFragment(w http.ResponseWriter, page, name string, data any) error
}

type service interface {
	GetJob(ctx context.Context, id string) (Job, error)
	GetPage(ctx context.Context, status, before string) ([]Job, string, error)
	CountJobs(ctx context.Context, status string) (int, error)
	GetDetail(ctx context.Context, id string) (*Detail, error)
	GetFile(ctx context.Context, id string, fileID int64) (*JobFile, error)
	Create(ctx context.Context, capture Capture) (Job, error)
	Preview(ctx context.Context, detail *Detail, supplierID string) error
	Save(ctx context.Context, id string, visit Visit, mergeInto string) (Job, error)
	Rework(ctx context.Context, id string, visit Visit) error
	Retry(ctx context.Context, id string) error
	Discard(ctx context.Context, id string) error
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

// GET /inbox?status=&before=
// The before value is the id of the last job of the previous page.
func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	status := r.URL.Query().Get("status")
	before := r.URL.Query().Get("before")

	jobs, next, err := h.service.GetPage(ctx, status, before)
	if err != nil {
		h.writeError(w, "inbox", err, "An error returned while getting the queue")
		return
	}

	summary, err := h.usage.Today(ctx)
	if err != nil {
		h.writeError(w, "inbox", err, "An error returned while getting the usage")
		return
	}

	if err := ctx.Err(); err != nil {
		logger.LogError(
			"job/handler",
			"context error",
			slog.Any("error", err),
			)
		w.WriteHeader(http.StatusRequestTimeout)
		return
	}

	viewData := h.getInboxViewData(status, before, next, h.reviewCount(ctx), jobs, summary)

	h.render(w, r, http.StatusOK, "inbox", "queue", viewData, &viewData.Nav)
}

// GET /capture
func (h *Handler) Capture(w http.ResponseWriter, r *http.Request) {
	viewData := h.getCaptureViewData(Capture{}, h.reviewCount(r.Context()), map[string]string{})

	h.render(w, r, http.StatusOK, "capture", "capture-panel", viewData, &viewData.Nav)
}

// POST /jobs
// Saves the visit as one job and opens it.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	capture, errs := readCapture(w, r)
	if len(errs) > 0 {
		viewData := h.getCaptureViewData(capture, h.reviewCount(ctx), errs)
		h.render(w, r, http.StatusUnprocessableEntity, "capture", "capture-panel", viewData, &viewData.Nav)
		return
	}

	job, err := h.service.Create(ctx, capture)
	if err != nil {
		h.writeError(w, "capture", err, "An error returned while saving the visit")
		return
	}

	ui.Redirect(w, r, "/jobs/" + job.ID)
}

// GET /jobs/{id}
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	detail, err := h.service.GetDetail(ctx, r.PathValue("id"))
	if err != nil {
		h.writeError(w, "job", err, "An error returned while getting the job")
		return
	}

	viewData := h.getJobPageViewData(detail, h.reviewCount(ctx), map[string]string{})

	h.render(w, r, http.StatusOK, "job", "job", viewData, &viewData.Nav)
}

// GET /jobs/{id}/status
// The inbox polls this for a waiting job. When the job is done,
// the response also updates the review badges.
func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	job, err := h.service.GetJob(ctx, r.PathValue("id"))
	if err != nil {
		h.writeError(w, "inbox", err, "An error returned while getting the job")
		return
	}

	if err := h.renderer.RenderFragment(w, "inbox", "queue-item", h.getJobViewData(&job)); err != nil {
		h.logRenderError(err)
		return
	}

	if !job.IsWaiting() {
		if err := h.renderer.RenderFragment(w, "inbox", "review-count-oob", h.reviewCount(ctx)); err != nil {
			h.logRenderError(err)
		}
	}
}

// GET /jobs/{id}/files/{file}
// One image of the job by its file id: a business card or a bottle photo.
func (h *Handler) File(w http.ResponseWriter, r *http.Request) {
	fileID, err := strconv.ParseInt(r.PathValue("file"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	file, err := h.service.GetFile(r.Context(), r.PathValue("id"), fileID)
	if err != nil {
		if !errors.Is(err, ErrMissingImage) {
			logger.LogError(
				"job/handler",
				"error returned while getting the file",
				slog.Any("error", err),
				)
		}
		http.NotFound(w, r)
		return
	}

	// The image of a job never changes.
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Type", file.MimeType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(file.Data)
}

// POST /jobs/{id}
// Saves the supplier, imports the price lists and saves the tastings. See Service.Save.
// A saved visit opens its result with a toast. A form with errors is shown again.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	detail, ok := h.getVisit(w, r)
	if !ok {
		return
	}

	visit, mergeInto, errs := readVisit(r, *detail.Visit)
	if len(errs) == 0 {
		job, err := h.service.Save(ctx, id, visit, mergeInto)
		switch {
		case err == nil:
			if err := ui.Location(w, r, resultURL(&job), viewmodels.Flash{Kind: "success", Message: "Visit saved."}); err != nil {
				h.writeError(w, "job", err, "An error returned while opening the result")
			}
			return
		case errors.Is(err, ErrNotEditable):
			ui.Redirect(w, r, "/jobs/" + id)
			return
		case isUserError(err):
			errs["form"] = err.Error()
		default:
			logger.LogError(
				"job/handler",
				"error returned while saving the visit",
				slog.Any("error", err),
				)
			errs["form"] = "The address book or the catalogue returned an error. Try again, or reconnect the Google account."
		}
	}

	h.renderVisit(w, r, detail, visit, mergeInto, errs)
}

// POST /jobs/{id}/preview
// Applies the edited mappings to every row and shows the form again. It never calls the model.
func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	detail, ok := h.getVisit(w, r)
	if !ok {
		return
	}

	// The fields are only checked when the user saves.
	visit, mergeInto, _ := readVisit(r, *detail.Visit)

	h.renderVisit(w, r, detail, visit, mergeInto, map[string]string{})
}

// POST /jobs/{id}/rework
// Sends the price lists to the model again, with the corrections of the form and the note.
// The fields are not checked, because the model is asked to fix them.
func (h *Handler) Rework(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	detail, ok := h.getVisit(w, r)
	if !ok {
		return
	}

	visit, mergeInto, _ := readVisit(r, *detail.Visit)

	err := h.service.Rework(r.Context(), id, visit)
	switch {
	case err == nil, errors.Is(err, ErrNotEditable):
		ui.Redirect(w, r, "/jobs/" + id)
	case errors.Is(err, ErrMissingNote):
		h.renderVisit(w, r, detail, visit, mergeInto, map[string]string{"note": err.Error()})
	case isUserError(err):
		h.renderVisit(w, r, detail, visit, mergeInto, map[string]string{"form": err.Error()})
	default:
		h.writeError(w, "job", err, "An error returned while queueing the rework")
	}
}

// Returns the job with its visit. A job without a visit, for example one that waits, opens again.
func (h *Handler) getVisit(w http.ResponseWriter, r *http.Request) (*Detail, bool) {
	id := r.PathValue("id")

	detail, err := h.service.GetDetail(r.Context(), id)
	if err != nil {
		h.writeError(w, "job", err, "An error returned while getting the job")
		return nil, false
	}

	if detail.Visit == nil {
		ui.Redirect(w, r, "/jobs/" + id)
		return nil, false
	}

	return detail, true
}

// Renders the review form with what the user sent, not with the extracted values.
// The previews use the contact that the user merges into, so the price changes are the changes for that supplier.
func (h *Handler) renderVisit(w http.ResponseWriter, r *http.Request, detail *Detail, visit Visit, mergeInto string, errs map[string]string) {
	ctx := r.Context()

	detail.Visit = &visit

	if err := h.service.Preview(ctx, detail, mergeInto); err != nil {
		h.writeError(w, "job", err, "An error returned while reading the price lists")
		return
	}

	status := http.StatusOK
	if len(errs) > 0 {
		status = http.StatusUnprocessableEntity
	}

	viewData := h.getJobPageViewData(detail, h.reviewCount(ctx), errs)

	h.render(w, r, status, "job", "job-form", viewData, &viewData.Nav)
}

// An error that the user can fix on the review page. Its message is shown on the form.
func isUserError(err error) bool {
	for _, target := range []error{
		product.ErrInvalidMapping,
		product.ErrMissingName,
		product.ErrMissingPrice,
		product.ErrMissingCase,
		product.ErrNoRows,
		document.ErrNoTable,
		document.ErrUnsupported,
		document.ErrOldExcel,
		tasting.ErrMissingWine,
		tasting.ErrInvalidDate,
		tasting.ErrNoTastings,
		ErrEmptyDocument,
		ErrMissingFile,
		ErrMissingSupplier,
	} {
		if errors.Is(err, target) {
			return true
		}
	}

	return false
}

// POST /jobs/{id}/retry
func (h *Handler) Retry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	if err := h.service.Retry(r.Context(), id); err != nil && !errors.Is(err, ErrNotEditable) {
		h.writeError(w, "job", err, "An error returned while retrying the job")
		return
	}

	ui.Redirect(w, r, "/jobs/" + id)
}

// POST /jobs/{id}/discard
func (h *Handler) Discard(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Discard(r.Context(), r.PathValue("id")); err != nil {
		h.writeError(w, "job", err, "An error returned while discarding the job")
		return
	}

	ui.Redirect(w, r, "/inbox")
}

// GET /jobs/rows/email
func (h *Handler) EmailRow(w http.ResponseWriter, r *http.Request) {
	if err := h.renderer.RenderFragment(w, "job", "email-row", ""); err != nil {
		h.logRenderError(err)
	}
}

// GET /jobs/rows/phone
func (h *Handler) PhoneRow(w http.ResponseWriter, r *http.Request) {
	if err := h.renderer.RenderFragment(w, "job", "phone-row", ""); err != nil {
		h.logRenderError(err)
	}
}

// Renders the fragment for an htmx request, and the full page for any other request.
// Only the full page has the sidebar, so only the full page gets the collections.
func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, page, fragment string, data any, nav *viewmodels.Nav) {
	// A status other than 200 must be sent before the body.
	// The 200 is left to the renderer, so a failed render can still send a 500.
	if status != http.StatusOK {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
	}

	var err error
	if ui.IsFragment(r) {
		err = h.renderer.RenderFragment(w, page, fragment, data)
	} else {
		nav.Collections = library.GetNavViewData(r.Context(), h.library)
		err = h.renderer.RenderPage(w, page, data)
	}

	if err != nil {
		h.logRenderError(err)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

// Logs the error and renders the error block.
// A job that does not exist gives a 404, any other error a 500.
func (h *Handler) writeError(w http.ResponseWriter, page string, err error, message string) {
	viewData := viewmodels.Error{
		Code: "INTERNAL_SERVER_ERROR",
		Message: message,
		Help: "Try to refresh the page",
	}
	status := http.StatusInternalServerError

	if errors.Is(err, sql.ErrNoRows) {
		viewData.Code = "NOT_FOUND"
		viewData.Help = "The job does not exist, or it was discarded"
		status = http.StatusNotFound
	} else {
		logger.LogError(
			"job/handler",
			message,
			slog.Any("error", err),
			)
	}

	w.WriteHeader(status)

	if err := h.renderer.RenderFragment(w, page, "error", &viewData); err != nil {
		h.logRenderError(err)
	}
}

func (h *Handler) logRenderError(err error) {
	logger.LogError(
		"job/handler",
		"error returned while rendering",
		slog.Any("error", err),
		)
}

// The number for the review badge. An error is logged and gives 0,
// because the badge must not stop the page.
func (h *Handler) reviewCount(ctx context.Context) int {
	count, err := h.service.CountJobs(ctx, StatusReview)
	if err != nil {
		logger.LogError(
			"job/handler",
			"error returned while counting jobs",
			slog.Any("error", err),
			)
	}

	return count
}

func (h *Handler) getInboxViewData(status, before, next string, reviewCount int, jobs []Job, summary *usage.Summary) *viewmodels.Inbox {
	viewData := viewmodels.Inbox{
		Layout: viewmodels.Layout{
			Page: viewmodels.Page{Title: "Inbox"},
			Nav: viewmodels.Nav{Active: "inbox", ReviewCount: reviewCount},
		},
		Filter: status,
		ReviewCount: reviewCount,
		Jobs: make([]viewmodels.Job, len(jobs)),
		Usage: GetUsageViewData(summary),
	}

	if before != "" {
		viewData.NewestURL = inboxURL(status, "")
	}

	if next != "" {
		viewData.OlderURL = inboxURL(status, next)
	}

	for i := range jobs {
		viewData.Jobs[i] = h.getJobViewData(&jobs[i])
	}

	return &viewData
}

func (h *Handler) getCaptureViewData(capture Capture, reviewCount int, errs map[string]string) *viewmodels.Capture {
	return &viewmodels.Capture{
		Layout: viewmodels.Layout{
			Page: viewmodels.Page{Title: "New visit"},
			Nav: viewmodels.Nav{Active: "capture", ReviewCount: reviewCount},
		},
		Context: capture.Context,
		Errors: errs,
	}
}

func (h *Handler) getJobPageViewData(detail *Detail, reviewCount int, errs map[string]string) *viewmodels.JobPage {
	job := detail.Job

	viewData := viewmodels.JobPage{
		Layout: viewmodels.Layout{
			Page: viewmodels.Page{Title: job.Title()},
			Nav: viewmodels.Nav{Active: "inbox", ReviewCount: reviewCount},
		},
		Job: viewmodels.JobDetail{
			Job: h.getJobViewData(&job),
			Context: job.Context,
		},
		Errors: errs,
	}

	for _, file := range detail.Files {
		viewData.Job.Files = append(viewData.Job.Files, viewmodels.Attachment{
			Name: file.Name,
			Size: formatSize(file.Size),
			Role: roleLabel(file.Role),
		})

		if file.Role == RoleCard {
			viewData.Job.CardURLs = append(viewData.Job.CardURLs, fileURL(job.ID, file.ID))
			viewData.Job.HasSupplier = true
		}
	}

	if job.Status == StatusCompleted {
		visit := job.Visit()
		if job.ResultID != "" {
			viewData.Job.ContactURL = contactURL(job.ResultID)
		}
		if len(visit.PriceLists) > 0 || len(visit.Kept()) > 0 {
			viewData.Job.CatalogueURL = resultURL(&job)
		}
	}

	if visit := detail.Visit; visit != nil {
		addVisitViewData(&viewData, detail)
	}

	if d := detail.Duplicate; d != nil {
		viewData.Job.Duplicate = &viewmodels.Duplicate{
			ID: d.ID,
			Name: d.Name,
			Company: d.Company,
			Email: d.Email,
			Reason: d.Reason,
		}
	}

	// The prompt and the schema share one version. See contact/prompt.go.
	// A visit makes one request per step. The page shows the last one.
	if u := detail.Usage; u != nil {
		viewData.Job.Meta = &viewmodels.Meta{
			Model: u.Model,
			PromptVersion: u.PromptVersion,
			SchemaVersion: u.PromptVersion,
			SourceHash: job.SourceHash,
			Tokens: fmt.Sprintf("%d in · %d out", u.PromptTokens, u.CompletionTokens),
			Cost: usage.FormatCost(u.CostMicros),
			Duration: fmt.Sprintf("%.1f s", float64(u.DurationMs) / 1000),
		}
	}

	return &viewData
}

// Adds the supplier, the price lists and the tastings of the visit.
func addVisitViewData(viewData *viewmodels.JobPage, detail *Detail) {
	visit := detail.Visit
	c := visit.Supplier

	viewData.Job.Note = visit.Note
	viewData.Job.HasSupplier = viewData.Job.HasSupplier || len(visit.PriceLists) > 0 || visit.HasSupplier()
	viewData.Job.Contact = viewmodels.ContactFields{
		FirstName: c.FirstName,
		LastName: c.LastName,
		Company: c.Company,
		JobTitle: c.JobTitle,
		Emails: c.Emails,
		PhoneNumbers: c.PhoneNumbers,
		Website: c.Website,
		Address: c.Address,
		Notes: c.Notes,
	}

	for i, list := range visit.PriceLists {
		var item ListDetail
		if i < len(detail.Lists) {
			item = detail.Lists[i]
		}

		viewData.Job.PriceLists = append(viewData.Job.PriceLists, getPriceListViewData("p" + strconv.Itoa(i) + ".", list, item, viewData.Errors))
	}

	viewData.Job.TastedOn = visit.TastedOn

	for i, entry := range visit.Entries {
		viewData.Job.Tastings = append(viewData.Job.Tastings, getEntryViewData("t" + strconv.Itoa(i) + ".", viewData.Job.ID, entry, viewData.Errors))
	}
}

// One price list: the price settings, the mapping, the summary and the preview rows.
// The errors of the list have the prefix of the list, for example "p0.currency". The list gets them without it.
func getPriceListViewData(prefix string, list PriceList, item ListDetail, errs map[string]string) viewmodels.PriceListFields {
	mapping := list.Mapping

	row := viewmodels.PriceListFields{
		Prefix: prefix,
		Name: item.Name,
		Prices: viewmodels.PriceFields{
			Currency: mapping.Currency,
			PriceBasis: mapping.PriceBasis,
			TaxIncluded: mapping.TaxIncluded,
		},
		Errors: errorsWithPrefix(prefix, errs),
	}

	if mapping.VatPercent > 0 {
		row.Prices.VatPercent = strconv.FormatFloat(mapping.VatPercent, 'f', -1, 64)
	}

	if item.MappingError != "" && row.Errors["mapping"] == "" {
		row.Errors["mapping"] = item.MappingError
	}

	if table := item.Table; table != nil {
		for i, header := range table.Headers {
			row.Mapping = append(row.Mapping, viewmodels.MappingRow{
				Source: header,
				Field: cmp.Or(mapping.Fields[header], product.FieldIgnore),
				Sample: table.Sample(i),
			})
		}
	}

	summary := list.Summary
	if item.Preview != nil {
		summary = &item.Preview.Summary
	}

	if summary != nil {
		row.Summary = &viewmodels.ProductSummary{
			Rows: summary.Rows,
			New: summary.New,
			Changed: summary.Changed,
			Unchanged: summary.Unchanged,
			Probable: summary.Probable,
			Skipped: summary.Skipped,
		}
	}

	if item.Preview == nil {
		return row
	}

	for _, change := range item.Preview.Changes {
		line := viewmodels.ProductChange{
			Producer: change.Producer,
			Name: change.Name,
			Vintage: product.FormatVintage(int64(change.Vintage)),
			Volume: product.FormatVolume(int64(change.VolumeMl)),
			NetPrice: product.FormatPrice(change.PriceMicros),
			Currency: mapping.Currency,
			Change: change.Kind,
		}

		if change.Kind == product.ChangeChanged {
			line.OldPrice = product.FormatPrice(change.OldPriceMicros)
		}

		if change.Match != nil {
			line.Match = strings.TrimSpace(change.Match.Producer + " " + change.Match.Name)
			line.Score = strconv.Itoa(change.Score) + " %"
		}

		row.Products = append(row.Products, line)
	}

	return row
}

// One tasted wine, with its bottle photos, its match and its WSET notes.
// The errors of an entry have the prefix of the entry, for example "t0.score". The entry gets them without it.
func getEntryViewData(prefix, jobID string, entry tasting.Entry, errs map[string]string) viewmodels.TastingEntry {
	row := viewmodels.TastingEntry{
		Prefix: prefix,
		Heading: entry.Heading,
		Producer: entry.Wine.Producer,
		Name: entry.Wine.Name,
		Vintage: product.FormatVintage(int64(entry.Wine.Vintage)),
		VolumeMl: strconv.Itoa(entry.Wine.VolumeMl),
		Thoughts: entry.Thoughts,
		Score: tasting.FormatScore(entry.Score),
		Skip: entry.Skip,
		UseMatch: entry.UseMatch,
		Sections: entry.Notes.Sections(prefix, false),
		Errors: errorsWithPrefix(prefix, errs),
	}

	if m := entry.Match; m != nil {
		row.Match = &viewmodels.WineMatch{
			Label: m.Wine.Label(),
			Score: strconv.Itoa(m.Score) + " %",
			Listed: m.Listed,
		}
	}

	for _, fileID := range entry.Bottles {
		row.BottleURLs = append(row.BottleURLs, fileURL(jobID, fileID))
	}

	return row
}

func errorsWithPrefix(prefix string, errs map[string]string) map[string]string {
	own := map[string]string{}
	for key, message := range errs {
		if field, ok := strings.CutPrefix(key, prefix); ok {
			own[field] = message
		}
	}

	return own
}

func (h *Handler) getJobViewData(j *Job) viewmodels.Job {
	return viewmodels.Job{
		ID: j.ID,
		Title: j.Title(),
		FileName: j.FileName,
		FileType: j.FileType,
		Kind: j.Kind,
		Status: j.Status,
		CreatedAt: FormatTime(time.Unix(j.CreatedAt, 0), time.Now()),
		Error: j.Error,
	}
}

// Shared with the overview, which shows the same job rows.
// A job of today shows the time, an older job also shows the day.
func FormatTime(t, now time.Time) string {
	switch {
	case t.YearDay() == now.YearDay() && t.Year() == now.Year():
		return t.Format("15:04")
	case t.Year() == now.Year():
		return t.Format("2 Jan, 15:04")
	default:
		return t.Format("2 Jan 2006")
	}
}

// Where a saved visit opens: the wines of its price lists, the catalogue for a tasting,
// or the contact for a business card alone.
func resultURL(j *Job) string {
	visit := j.Visit()

	switch {
	case len(visit.PriceLists) > 0:
		return "/catalogue?q=" + url.QueryEscape(j.Title())
	case len(visit.Kept()) > 0:
		return "/catalogue"
	case j.ResultID != "":
		return contactURL(j.ResultID)
	}

	return "/inbox"
}

// The contact is a Google contact, for example "people/c123".
func contactURL(id string) string {
	return "/contacts/" + strings.TrimPrefix(id, "people/")
}

func fileURL(jobID string, fileID int64) string {
	return "/jobs/" + jobID + "/files/" + strconv.FormatInt(fileID, 10)
}

func roleLabel(role string) string {
	switch role {
	case RoleCard:
		return "Business card"
	case RolePriceList:
		return "Price list"
	case RoleBottle:
		return "Bottle"
	default:
		return "Tasting notes"
	}
}

func inboxURL(status, before string) string {
	query := url.Values{}
	if status != "" {
		query.Set("status", status)
	}
	if before != "" {
		query.Set("before", before)
	}

	if len(query) == 0 {
		return "/inbox"
	}

	return "/inbox?" + query.Encode()
}

// Shared with the overview, which shows the same usage panel.
func GetUsageViewData(summary *usage.Summary) viewmodels.Usage {
	return viewmodels.Usage{
		Model: summary.Model,
		RequestsToday: int(summary.Requests),
		EstimatedCost: usage.FormatCost(summary.CostMicros),
	}
}

func formatSize(bytes int64) string {
	switch {
	case bytes < 1024:
		return fmt.Sprintf("%d B", bytes)
	case bytes < 1024 * 1024:
		return fmt.Sprintf("%d KB", bytes / 1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(bytes) / (1024 * 1024))
	}
}
