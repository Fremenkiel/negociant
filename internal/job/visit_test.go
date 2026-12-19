package job

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/testutil"
	"github.com/fremenkiel/negociant/internal/ui"
)

// The business card of the rep. The company is the company of the price list.
const testRep = `{
	"first_name": "Jean-Marc",
	"last_name": "Roulot",
	"company": "Domaine Roulot",
	"job_title": "Owner",
	"emails": ["jm@roulot.fr"],
	"phone_numbers": [],
	"website": null,
	"address": null,
	"notes": null
}`

// One tasted wine that is on the price list of the visit, and on no other list.
const testVisitTasting = `{"tastings": [
	{
		"heading": "Tessons 19",
		"bottles": [1],
		"producer": "Domaine Roulot",
		"name": "Meursault Tessons",
		"vintage": 2019,
		"volume_ml": null,
		"notes": {"acidity": "high", "quality": "outstanding"},
		"thoughts": null,
		"score": 95
	}
]}`

// Runs one whole visit through the router and the real templates.
// The card, the price list, the notes and the bottle are read by three model requests.
// One save creates the supplier, imports the price list, and links the tasting to the wine of the list.
func TestHandlerVisitFlow(t *testing.T) {
	contacts := &mockContacts{}
	database := testutil.NewDatabase(t)
	products := newProductService(database)
	tastings := newTastingService(database)
	model := &mockLlm{contents: map[string]string{
		"contact": testRep,
		"price_list": testMapping,
		"tasting": testVisitTasting,
	}}
	service := NewService(NewRepository(database), contacts, products, tastings, model, &mockUsage{})

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, &mockModelSummary{}, &mockLibrary{}))

	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	writer.WriteField("context", "Tasting at the domaine.")
	for _, file := range []struct{ field, name string; data []byte }{
		{"cards", "card.png", testImage},
		{"price_lists", "tarif.csv", []byte(testPriceList)},
		{"notes", "notes.txt", []byte("Tessons 19\nAcidity high\n")},
		{"bottles", "tessons.png", testImage},
	} {
		part, err := writer.CreateFormFile(file.field, file.name)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(file.data)
	}
	writer.Close()

	response := serve(t, mux, http.MethodPost, "/jobs", strings.NewReader(b.String()), writer.FormDataContentType())
	expect(t, response, http.StatusOK, "")
	location := response.Header().Get("HX-Redirect")

	service.drain(t.Context())

	if len(model.requests) != 3 {
		t.Fatalf("unexpected model requests, 3 got %d", len(model.requests))
	}

	// The rep from the card keeps the name. The price list adds the email of the company.
	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, `value="Jean-Marc"`)
	expect(t, response, http.StatusOK, `value="jm@roulot.fr"`)
	expect(t, response, http.StatusOK, `value="contact@roulot.fr"`)
	expect(t, response, http.StatusOK, `name="p0.map.Prix carton HT"`)
	expect(t, response, http.StatusOK, "2 new")
	expect(t, response, http.StatusOK, "Wine found on the price list")
	expect(t, response, http.StatusOK, "Meursault Tessons 2019")
	expect(t, response, http.StatusOK, location + "/files/1")
	expect(t, response, http.StatusOK, "Tasting at the domaine.")

	form := url.Values{
		"first_name": {"Jean-Marc"},
		"last_name": {"Roulot"},
		"company": {"Domaine Roulot"},
		"emails": {"jm@roulot.fr", "contact@roulot.fr"},
		"merge_into": {""},
		"p0.currency": {"EUR"},
		"p0.price_basis": {"case"},
		"p0.map.Réf": {"supplier_sku"},
		"p0.map.Cuvée": {"product_name"},
		"p0.map.Millésime": {"vintage"},
		"p0.map.Carton": {"case_quantity"},
		"p0.map.Prix carton HT": {"net_price"},
		"tasted_on": {"2026-12-18"},
		"t0.producer": {"Domaine Roulot"}, "t0.name": {"Meursault Tessons"}, "t0.vintage": {"2019"}, "t0.volume_ml": {"750"},
		"t0.use_match": {"true"}, "t0.acidity": {"high"}, "t0.score": {"95"},
	}
	response = serve(t, mux, http.MethodPost, location, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusOK, "")

	if got := response.Header().Get("HX-Location"); !strings.Contains(got, `"path":"/catalogue?q=Domaine+Roulot"`) {
		t.Fatalf("unexpected HX-Location, /catalogue?q=Domaine+Roulot got %s", got)
	}

	if contacts.created != 1 {
		t.Fatalf("unexpected contacts created, 1 got %d", contacts.created)
	}

	// The tasted wine is the wine of the list, so the catalogue has the two wines of the list and no third.
	count, err := products.Count(t.Context())
	if err != nil || count != 2 {
		t.Fatalf("unexpected catalogue count, 2 got %d (%v)", count, err)
	}

	wines, err := products.Search(t.Context(), "Tessons")
	if err != nil || len(wines) != 1 {
		t.Fatalf("unexpected wines, 1 got %d (%v)", len(wines), err)
	}

	tessons := wines[0]
	if len(tessons.Offers) != 1 || tessons.Offers[0].SupplierID != "people/new" || tessons.Score != 95 {
		t.Fatalf("unexpected wine, one offer of people/new and a score of 95 got %+v", tessons)
	}

	tasted, err := tastings.ByWine(t.Context(), tessons.ID)
	if err != nil || len(tasted) != 1 || !tasted[0].Image {
		t.Fatalf("unexpected tastings, 1 with a photo got %+v (%v)", tasted, err)
	}

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Visit saved.")
	expect(t, response, http.StatusOK, `href="/contacts/new"`)
}
