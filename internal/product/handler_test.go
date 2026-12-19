package product

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/testutil"
	"github.com/fremenkiel/negociant/internal/ui"
)

// Renders the catalogue and the merge page through the router and the real templates,
// then merges the suggestion.
func TestHandlerFlow(t *testing.T) {
	service := NewService(NewRepository(testutil.NewDatabase(t)))
	other := Row{Producer: "Roulot", Name: "Meursault Tesson", Vintage: 2020, VolumeMl: 750, PriceMicros: 90_000_000}

	for _, in := range []Import{
		{SupplierID: "people/a", SupplierName: "Cave A", Currency: "EUR", Rows: []Row{tessons, puligny}},
		{SupplierID: "people/b", SupplierName: "Cave B", Currency: "CHF", Rows: []Row{other, puligny}},
	} {
		if _, err := service.Import(t.Context(), in); err != nil {
			t.Fatal(err)
		}
	}

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, newTastingService(t), &mockLibrary{}))

	response := serve(mux, http.MethodGet, "/catalogue")
	expect(t, response, http.StatusOK, "Probable duplicates: 1")
	expect(t, response, http.StatusOK, `<span class="section__count mono">3</span>`)
	expect(t, response, http.StatusOK, `href="/contacts/b"`)
	expect(t, response, http.StatusOK, `80.00 <span class="muted">EUR</span>`)

	response = serve(mux, http.MethodGet, "/catalogue?q=Cave+B")
	expect(t, response, http.StatusOK, "Puligny-Montrachet")

	response = serve(mux, http.MethodGet, "/catalogue/merges")
	expect(t, response, http.StatusOK, "Meursault Tesson")
	expect(t, response, http.StatusOK, "Cave B")

	suggestions, err := service.Suggestions(t.Context())
	if err != nil || len(suggestions) != 1 {
		t.Fatalf("unexpected suggestions, 1 got %d (%v)", len(suggestions), err)
	}

	request := httptest.NewRequest(http.MethodPost, "/catalogue/merges/" + strconv.FormatInt(suggestions[0].ID, 10), nil)
	request.Header.Set("HX-Request", "true")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	expect(t, response, http.StatusOK, "")

	if got := response.Header().Get("HX-Trigger"); !strings.Contains(got, "Wines merged.") {
		t.Fatalf("unexpected HX-Trigger, %s", got)
	}

	response = serve(mux, http.MethodGet, "/catalogue/merges")
	expect(t, response, http.StatusOK, "No merge suggestions")
}

// The catalogue lists a tasted wine without an offer, and the wine page shows
// the offers, the price history and the tastings of one wine.
func TestHandlerWine(t *testing.T) {
	database := testutil.NewDatabase(t)
	service := NewService(NewRepository(database))
	tastings := tasting.NewService(tasting.NewRepository(database))

	if _, err := service.Import(t.Context(), Import{
		SupplierID: "people/c7", SupplierName: "Cave Lafayette", Currency: "EUR", Rows: []Row{tessons},
	}); err != nil {
		t.Fatal(err)
	}

	tasted, err := service.Ensure(t.Context(), Wine{Producer: "Clos Rougeard", Name: "Le Bourg", Vintage: 2017, VolumeMl: 750})
	if err != nil {
		t.Fatal(err)
	}

	if err := tastings.Save(t.Context(), tasting.Save{TastedOn: "2026-12-18", Entries: []tasting.SaveEntry{
		{Entry: tasting.Entry{Heading: "Roulot Tessons 20", Notes: tasting.Notes{"acidity": "high"}, Score: 95}, WineID: 1, Image: []byte("PNG"), ImageType: "image/png"},
		{Entry: tasting.Entry{Thoughts: "Needs ten years."}, WineID: tasted},
	}}); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, tastings, &mockLibrary{}))

	response := serve(mux, http.MethodGet, "/catalogue")
	expect(t, response, http.StatusOK, `<span class="section__count mono">2</span>`)
	expect(t, response, http.StatusOK, `href="/catalogue/1"`)
	expect(t, response, http.StatusOK, "Le Bourg")
	expect(t, response, http.StatusOK, `<td class="num mono">95</td>`)

	response = serve(mux, http.MethodGet, "/catalogue/1")
	expect(t, response, http.StatusOK, "Cave Lafayette")
	expect(t, response, http.StatusOK, `href="/contacts/c7"`)
	expect(t, response, http.StatusOK, "Roulot Tessons 20")
	expect(t, response, http.StatusOK, "<dd>high</dd>")
	expect(t, response, http.StatusOK, "/catalogue/tastings/1/image")

	response = serve(mux, http.MethodGet, "/catalogue/tastings/1/image")
	expect(t, response, http.StatusOK, "PNG")

	response = serve(mux, http.MethodGet, "/catalogue/" + strconv.FormatInt(tasted, 10))
	expect(t, response, http.StatusOK, "No supplier offers this wine yet")
	expect(t, response, http.StatusOK, "Needs ten years.")

	response = serve(mux, http.MethodGet, "/catalogue/99")
	expect(t, response, http.StatusNotFound, "")

	response = post(mux, "/catalogue/tastings/1", "wine_id=1&thoughts=Buy+six.&score=101")
	expect(t, response, http.StatusUnprocessableEntity, "Enter a score from 1 to 100")
	expect(t, response, http.StatusUnprocessableEntity, "Buy six.")

	response = post(mux, "/catalogue/tastings/1", "wine_id=1&thoughts=Buy+six.&score=96")
	expect(t, response, http.StatusOK, "")

	if got := response.Header().Get("HX-Location"); !strings.Contains(got, `"path":"/catalogue/1"`) {
		t.Fatalf("unexpected HX-Location, /catalogue/1 got %s", got)
	}

	response = serve(mux, http.MethodGet, "/catalogue/1")
	expect(t, response, http.StatusOK, "Buy six.")
	expect(t, response, http.StatusOK, `value="96"`)
}

func newTastingService(t *testing.T) *tasting.Service {
	return tasting.NewService(tasting.NewRepository(testutil.NewDatabase(t)))
}

func post(mux *http.ServeMux, target, form string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("HX-Request", "true")

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	return response
}

func serve(mux *http.ServeMux, method, target string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(method, target, nil))

	return response
}

func expect(t *testing.T, response *httptest.ResponseRecorder, status int, content string) {
	t.Helper()

	if response.Code != status {
		t.Fatalf("unexpected status code, %d got %d: %s", status, response.Code, response.Body.String())
	}

	if !strings.Contains(response.Body.String(), content) {
		t.Fatalf("unexpected response body, %q not in %s", content, response.Body.String())
	}
}

type mockLibrary struct {}

func (m *mockLibrary) Collections(ctx context.Context) ([]library.Collection, error) {
	return []library.Collection{
		{Key: library.KeyProducts, Label: "Catalogue", Href: "/catalogue", Count: 3},
	}, nil
}
