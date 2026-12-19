package product

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/ui"
	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
)

type renderer interface {
	RenderPage(w http.ResponseWriter, page string, data any) error
	RenderFragment(w http.ResponseWriter, page, name string, data any) error
}

type service interface {
	Search(ctx context.Context, query string) ([]CatalogueWine, error)
	Get(ctx context.Context, id int64) (*WineDetail, error)
	Count(ctx context.Context) (int, error)
	CountSuggestions(ctx context.Context) (int, error)
	Suggestions(ctx context.Context) ([]Suggestion, error)
	Merge(ctx context.Context, id int64) error
	Dismiss(ctx context.Context, id int64) error
}

// The tastings of a wine. A tasting belongs to the wine, so the wine page shows and edits it.
type tastingService interface {
	ByWine(ctx context.Context, wineID int64) ([]tasting.Tasting, error)
	GetImage(ctx context.Context, id int64) (tasting.GetTastingImageRow, error)
	UpdateReview(ctx context.Context, id int64, thoughts string, score int) (int64, error)
}

type Handler struct {
	renderer	renderer
	service		service
	tastings	tastingService
	library		library.CollectionService
}

func NewHandler(r renderer, s service, t tastingService, l library.CollectionService) *Handler {
	return &Handler{renderer: r, service: s, tastings: t, library: l}
}

// GET /catalogue?q=
func (h *Handler) Index(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	wines, err := h.service.Search(ctx, query)
	if err != nil {
		h.writeError(w, "catalogue", err, "An error returned while searching the catalogue")
		return
	}

	total := len(wines)
	if query == "" {
		if total, err = h.service.Count(ctx); err != nil {
			h.writeError(w, "catalogue", err, "An error returned while counting the wines")
			return
		}
	}

	mergeCount, err := h.service.CountSuggestions(ctx)
	if err != nil {
		h.writeError(w, "catalogue", err, "An error returned while counting the suggestions")
		return
	}

	viewData := h.getCatalogueViewData(query, total, mergeCount, wines)

	if ui.IsFragment(r) {
		err = h.renderer.RenderFragment(w, "catalogue", "product-table", viewData)
	} else {
		viewData.Nav.Collections = library.GetNavViewData(ctx, h.library)
		err = h.renderer.RenderPage(w, "catalogue", viewData)
	}

	if err != nil {
		h.logRenderError(w, err)
	}
}

// GET /catalogue/{id}
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	h.show(w, r, id, http.StatusOK, 0, map[string]string{})
}

// POST /catalogue/tastings/{id}
// Changes the thoughts and the score of one tasting. The wine page opens again with a toast.
func (h *Handler) UpdateTasting(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	wineID, err := strconv.ParseInt(r.PostFormValue("wine_id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	score, message := tasting.ParseScore(r.PostFormValue("score"))
	if message != "" {
		h.show(w, r, wineID, http.StatusUnprocessableEntity, id, map[string]string{"score": message})
		return
	}

	if wineID, err = h.tastings.UpdateReview(ctx, id, r.PostFormValue("thoughts"), score); err != nil {
		h.writeError(w, "wine", err, "An error returned while saving the tasting")
		return
	}

	if err := ui.Location(w, r, wineURL(wineID), viewmodels.Flash{Kind: "success", Message: "Tasting saved."}); err != nil {
		h.writeError(w, "wine", err, "An error returned while opening the wine")
	}
}

// GET /catalogue/tastings/{id}/image
func (h *Handler) TastingImage(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	image, err := h.tastings.GetImage(r.Context(), id)
	if err != nil || len(image.Image) == 0 {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			logger.LogError(
				"product/handler",
				"error returned while getting the image",
				slog.Any("error", err),
				)
		}
		http.NotFound(w, r)
		return
	}

	// The photo of a tasting never changes.
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("Content-Type", image.ImageType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(image.Image)
}

// Renders the wine page. The tasting with the id failed gets the errors
// and keeps what the user sent.
func (h *Handler) show(w http.ResponseWriter, r *http.Request, id int64, status int, failed int64, errs map[string]string) {
	ctx := r.Context()

	wine, err := h.service.Get(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.writeError(w, "wine", err, "An error returned while getting the wine")
		return
	}

	tastings, err := h.tastings.ByWine(ctx, id)
	if err != nil {
		h.writeError(w, "wine", err, "An error returned while getting the tastings")
		return
	}

	viewData := h.getWineViewData(wine, tastings)
	for i := range viewData.Tastings {
		if viewData.Tastings[i].ID == strconv.FormatInt(failed, 10) {
			viewData.Tastings[i].Errors = errs
			viewData.Tastings[i].Thoughts = r.PostFormValue("thoughts")
			viewData.Tastings[i].Score = r.PostFormValue("score")
		}
	}
	viewData.Nav.Collections = library.GetNavViewData(ctx, h.library)

	if status != http.StatusOK {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
	}

	if err := h.renderer.RenderPage(w, "wine", viewData); err != nil {
		h.logRenderError(w, err)
	}
}

// GET /catalogue/merges
func (h *Handler) Merges(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	suggestions, err := h.service.Suggestions(ctx)
	if err != nil {
		h.writeError(w, "merges", err, "An error returned while getting the suggestions")
		return
	}

	viewData := h.getMergesViewData(suggestions)
	viewData.Nav.Collections = library.GetNavViewData(ctx, h.library)

	if err := h.renderer.RenderPage(w, "merges", viewData); err != nil {
		h.logRenderError(w, err)
	}
}

// POST /catalogue/merges/{id}
func (h *Handler) Merge(w http.ResponseWriter, r *http.Request) {
	h.resolve(w, r, h.service.Merge, "Wines merged.")
}

// POST /catalogue/merges/{id}/dismiss
func (h *Handler) Dismiss(w http.ResponseWriter, r *http.Request) {
	h.resolve(w, r, h.service.Dismiss, "Kept as different wines.")
}

// Runs the action on the suggestion and opens the merge page again with a toast.
// A suggestion that is already resolved, for example in a second tab, is not an error.
func (h *Handler) resolve(w http.ResponseWriter, r *http.Request, action func(context.Context, int64) error, message string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	err = action(r.Context(), id)
	if err != nil && !errors.Is(err, ErrNotOpen) && !errors.Is(err, sql.ErrNoRows) {
		h.writeError(w, "merges", err, "An error returned while saving the choice")
		return
	}

	if err := ui.Location(w, r, "/catalogue/merges", viewmodels.Flash{Kind: "success", Message: message}); err != nil {
		h.writeError(w, "merges", err, "An error returned while opening the merge page")
	}
}

func (h *Handler) writeError(w http.ResponseWriter, page string, err error, message string) {
	logger.LogError(
		"product/handler",
		message,
		slog.Any("error", err),
		)

	w.WriteHeader(http.StatusInternalServerError)

	if err := h.renderer.RenderFragment(w, page, "error", &viewmodels.Error{
		Code: "INTERNAL_SERVER_ERROR",
		Message: message,
		Help: "Try to refresh the page",
	}); err != nil {
		logger.LogError(
			"product/handler",
			"error returned while rendering",
			slog.Any("error", err),
			)
	}
}

func (h *Handler) logRenderError(w http.ResponseWriter, err error) {
	logger.LogError(
		"product/handler",
		"error returned while rendering",
		slog.Any("error", err),
		)
	w.WriteHeader(http.StatusInternalServerError)
}

func (h *Handler) getLayoutViewData(title string) viewmodels.Layout {
	return viewmodels.Layout{
		Page: viewmodels.Page{Title: title},
		Nav: viewmodels.Nav{Active: "library", Collection: library.KeyProducts},
	}
}

func (h *Handler) getCatalogueViewData(query string, total, mergeCount int, wines []CatalogueWine) *viewmodels.Catalogue {
	viewData := viewmodels.Catalogue{
		Layout: h.getLayoutViewData("Catalogue"),
		Query: query,
		Total: total,
		MergeCount: mergeCount,
		Products: make([]viewmodels.Product, len(wines)),
	}

	for i, wine := range wines {
		product := getProductViewData(wine.Wine)
		product.Score = tasting.FormatScore(wine.Score)

		for _, offer := range wine.Offers {
			product.Offers = append(product.Offers, viewmodels.Offer{
				Supplier: offer.SupplierName,
				SupplierURL: supplierURL(offer.SupplierID),
				NetPrice: FormatPrice(offer.PriceMicros),
				Currency: offer.Currency,
			})
		}

		viewData.Products[i] = product
	}

	return &viewData
}

func (h *Handler) getWineViewData(wine *WineDetail, tastings []tasting.Tasting) *viewmodels.WinePage {
	product := getProductViewData(wine.Wine)

	viewData := viewmodels.WinePage{
		Layout: h.getLayoutViewData(strings.TrimSpace(product.Producer + " " + product.Name)),
		Wine: product,
	}

	for _, offer := range wine.Offers {
		viewData.Offers = append(viewData.Offers, viewmodels.WineOffer{
			Supplier: offer.SupplierName,
			SupplierURL: supplierURL(offer.SupplierID),
			NetPrice: FormatPrice(offer.PriceMicros),
			Currency: offer.Currency,
			UpdatedAt: formatDate(offer.UpdatedAt),
		})
	}

	for _, price := range wine.Prices {
		viewData.Prices = append(viewData.Prices, viewmodels.PricePoint{
			Supplier: price.SupplierName,
			SupplierURL: supplierURL(price.SupplierID),
			NetPrice: FormatPrice(price.PriceMicros),
			Currency: price.Currency,
			Date: formatDate(price.CreatedAt),
		})
	}

	for _, t := range tastings {
		id := strconv.FormatInt(t.ID, 10)

		row := viewmodels.WineTasting{
			ID: id,
			TastedOn: t.TastedOn,
			Heading: t.Heading,
			Thoughts: t.Thoughts,
			Score: tasting.FormatScore(t.Score),
			Sections: t.Notes.Sections("", true),
			Errors: map[string]string{},
		}

		if t.Image {
			row.ImageURL = "/catalogue/tastings/" + id + "/image"
		}

		// The tastings are newest first, so the first photo is the newest.
		if viewData.ImageURL == "" {
			viewData.ImageURL = row.ImageURL
		}

		viewData.Tastings = append(viewData.Tastings, row)
	}

	return &viewData
}

func getProductViewData(wine Wine) viewmodels.Product {
	return viewmodels.Product{
		ID: strconv.FormatInt(wine.ID, 10),
		URL: wineURL(wine.ID),
		Producer: wine.Producer,
		Name: wine.Name,
		Vintage: FormatVintage(wine.Vintage),
		Volume: FormatVolume(wine.VolumeMl),
	}
}

func wineURL(id int64) string {
	return "/catalogue/" + strconv.FormatInt(id, 10)
}

// The supplier is a Google contact, for example "people/c123".
func supplierURL(id string) string {
	return "/contacts/" + strings.TrimPrefix(id, "people/")
}

func formatDate(unix int64) string {
	return time.Unix(unix, 0).Format(time.DateOnly)
}

func (h *Handler) getMergesViewData(suggestions []Suggestion) *viewmodels.Merges {
	viewData := viewmodels.Merges{
		Layout: h.getLayoutViewData("Merge suggestions"),
		Suggestions: make([]viewmodels.Suggestion, len(suggestions)),
	}

	for i, s := range suggestions {
		viewData.Suggestions[i] = viewmodels.Suggestion{
			ID: strconv.FormatInt(s.ID, 10),
			Score: strconv.Itoa(s.Score) + " %",
			Wine: getWineSummary(s.Wine, s.WineSuppliers),
			Match: getWineSummary(s.Match, s.MatchSuppliers),
		}
	}

	return &viewData
}

func getWineSummary(wine Wine, suppliers []string) viewmodels.WineSummary {
	return viewmodels.WineSummary{
		Producer: wine.Producer,
		Name: wine.Name,
		Vintage: FormatVintage(wine.Vintage),
		Volume: FormatVolume(wine.VolumeMl),
		Suppliers: strings.Join(suppliers, ", "),
	}
}
