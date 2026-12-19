package job

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/testutil"
	"github.com/fremenkiel/negociant/internal/ui"
)

// Two wines: the first is in the catalogue, the second is new.
// Bottle 1 is the first wine. Image 3 is the photo of the notes, so it is never a bottle.
const testTastings = `{"tastings": [
	{
		"heading": "Roulot Tessons 20",
		"bottles": [1, 3],
		"producer": "Domaine Roulot",
		"name": "Meursault Tessons",
		"vintage": 2020,
		"volume_ml": null,
		"notes": {
			"clarity": "clear", "intensity": "Medium", "colour": "lemon", "condition": "clean",
			"nose_intensity": "medium(+)", "aromas": "lemon, hazelnut, flint", "development": "youthful",
			"sweetness": "dry", "acidity": "high", "tannin": null, "alcohol": "medium", "body": "medium",
			"flavour_intensity": "medium(+)", "flavours": "lemon, toast", "finish": "long",
			"quality": "outstanding", "readiness": "too young"
		},
		"thoughts": null,
		"score": 95
	},
	{
		"heading": "Clos Rougeard Le Bourg",
		"bottles": [2],
		"producer": "Clos Rougeard",
		"name": "Le Bourg",
		"vintage": 2017,
		"volume_ml": 750,
		"notes": {
			"clarity": null, "intensity": null, "colour": "ruby", "condition": null,
			"nose_intensity": null, "aromas": "cassis", "development": null,
			"sweetness": null, "acidity": "very high", "tannin": "high", "alcohol": null, "body": "full",
			"flavour_intensity": null, "flavours": null, "finish": null,
			"quality": null, "readiness": null
		},
		"thoughts": "Needs ten years.",
		"score": null
	}
]}`

// Runs a visit with only tasting notes and bottles through the router and the real templates:
// capture, extract, review, save, and the tastings on their catalogue wines.
func TestHandlerTastingFlow(t *testing.T) {
	database := testutil.NewDatabase(t)
	products := newProductService(database)
	tastings := newTastingService(database)
	model := &mockLlm{content: testTastings}
	service := NewService(NewRepository(database), &mockContacts{}, products, tastings, model, &mockUsage{})

	// The first wine is in the catalogue, with an offer of one supplier.
	if _, err := products.Import(t.Context(), product.Import{
		SupplierID: "people/c7",
		SupplierName: "Cave Lafayette",
		Currency: "EUR",
		JobID: "price-list",
		Rows: []product.Row{{Producer: "Roulot", Name: "Meursault Tessons", Vintage: 2020, VolumeMl: 750, PriceMicros: 95_000_000}},
	}); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, &mockModelSummary{}, &mockLibrary{}))

	body, contentType := tastingForm(t)
	response := serve(t, mux, http.MethodPost, "/jobs", body, contentType)
	expect(t, response, http.StatusOK, "")
	location := response.Header().Get("HX-Redirect")

	service.drain(t.Context())

	// Only the tasting goes to the model. The bottles go first, then the notes. The text note goes as a document.
	if len(model.requests) != 1 {
		t.Fatalf("unexpected model requests, 1 got %d", len(model.requests))
	}

	request := model.requests[0]
	if len(request.Images) != 3 || !strings.Contains(request.Text, "3. tasting notes \"notes.png\"") || !strings.Contains(request.Text, "Acidity high") {
		t.Fatalf("unexpected request, 3 images and the notes got %d images: %s", len(request.Images), request.Text)
	}

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Wine found in the catalogue")
	expect(t, response, http.StatusOK, "Roulot Meursault Tessons 2020")
	expect(t, response, http.StatusOK, `<option value="high" selected>high</option>`)
	expect(t, response, http.StatusOK, `<option value="medium" selected>medium</option>`)
	expect(t, response, http.StatusOK, `name="t0.score" value="95"`)
	expect(t, response, http.StatusOK, "Needs ten years.")
	expect(t, response, http.StatusOK, location + "/files/1")

	// A visit without a card or a price list has no supplier.
	if strings.Contains(response.Body.String(), `name="first_name"`) {
		t.Fatal("unexpected supplier form for a tasting without a card or a price list")
	}

	// "very high" is no WSET value, so the acidity of the second wine is empty.
	if strings.Contains(response.Body.String(), "very high") {
		t.Fatal("unexpected value, very high is not on the WSET scale")
	}

	// The photo of the notes is no bottle.
	if strings.Contains(response.Body.String(), location + "/files/3") {
		t.Fatal("unexpected bottle, the photo of the notes is not a bottle")
	}

	form := url.Values{
		"tasted_on": {"2026-12-18"},
		"t0.producer": {"Domaine Roulot"}, "t0.name": {"Meursault Tessons"}, "t0.vintage": {"2020"}, "t0.volume_ml": {"750"},
		"t0.use_match": {"true"}, "t0.acidity": {"high"}, "t0.quality": {"outstanding"}, "t0.score": {"101"},
		"t1.producer": {"Clos Rougeard"}, "t1.name": {"Le Bourg"}, "t1.vintage": {"2017"}, "t1.volume_ml": {"750"},
		"t1.tannin": {"high"}, "t1.thoughts": {"Needs ten years."},
	}
	response = serve(t, mux, http.MethodPost, location, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusUnprocessableEntity, "Enter a score from 1 to 100")

	form.Set("t0.score", "95")
	response = serve(t, mux, http.MethodPost, location, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusOK, "")

	if got := response.Header().Get("HX-Location"); !strings.Contains(got, `"path":"/catalogue"`) {
		t.Fatalf("unexpected HX-Location, /catalogue got %s", got)
	}

	// The second wine is new, so it is added to the catalogue without an offer.
	count, err := products.Count(t.Context())
	if err != nil || count != 2 {
		t.Fatalf("unexpected catalogue count, 2 got %d (%v)", count, err)
	}

	// The first tasting goes to the wine of the catalogue, with the bottle photo.
	tasted, err := tastings.ByWine(t.Context(), 1)
	if err != nil || len(tasted) != 1 || tasted[0].Score != 95 || !tasted[0].Image || tasted[0].Heading != "Roulot Tessons 20" {
		t.Fatalf("unexpected tastings of wine 1, %+v (%v)", tasted, err)
	}

	tasted, err = tastings.ByWine(t.Context(), 2)
	if err != nil || len(tasted) != 1 || tasted[0].Thoughts != "Needs ten years." {
		t.Fatalf("unexpected tastings of wine 2, %+v (%v)", tasted, err)
	}

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Visit saved.")
}

// A merge of two wines keeps the tastings of the merged wine.
func TestTastingMerge(t *testing.T) {
	database := testutil.NewDatabase(t)
	products := newProductService(database)
	tastings := newTastingService(database)

	for _, row := range []product.Row{
		{Producer: "Roulot", Name: "Meursault Tessons", Vintage: 2020, VolumeMl: 750, PriceMicros: 1},
		{Producer: "Roulot", Name: "Meursault Tesson", Vintage: 2020, VolumeMl: 750, PriceMicros: 1},
	} {
		if _, err := products.Import(t.Context(), product.Import{SupplierID: "people/a", Currency: "EUR", Rows: []product.Row{row}}); err != nil {
			t.Fatal(err)
		}
	}

	if err := tastings.Save(t.Context(), tasting.Save{TastedOn: "2026-12-18", Entries: []tasting.SaveEntry{
		{Entry: tasting.Entry{Score: 90}, WineID: 2},
	}}); err != nil {
		t.Fatal(err)
	}

	suggestions, err := products.Suggestions(t.Context())
	if err != nil || len(suggestions) != 1 {
		t.Fatalf("unexpected suggestions, 1 got %d (%v)", len(suggestions), err)
	}

	if err := products.Merge(t.Context(), suggestions[0].ID); err != nil {
		t.Fatal(err)
	}

	tasted, err := tastings.ByWine(t.Context(), 1)
	if err != nil || len(tasted) != 1 {
		t.Fatalf("unexpected tastings of the kept wine, 1 got %d (%v)", len(tasted), err)
	}
}

// A visit with two bottles, a photo of the notes and the notes as text.
func tastingForm(t *testing.T) (*strings.Reader, string) {
	t.Helper()

	var b bytes.Buffer
	writer := multipart.NewWriter(&b)

	for _, file := range []struct{ field, name string; data []byte }{
		{"bottles", "roulot.png", testImage},
		{"bottles", "rougeard.png", testImage},
		{"notes", "notes.png", testImage},
		{"notes", "notes.txt", []byte("Roulot Tessons 20\nAcidity high\n")},
	} {
		part, err := writer.CreateFormFile(file.field, file.name)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(file.data)
	}

	writer.Close()

	return strings.NewReader(b.String()), writer.FormDataContentType()
}
