package job

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/testutil"
	"github.com/fremenkiel/negociant/internal/ui"
)

const testPriceList = "Domaine Roulot\ncontact@roulot.fr\n\nRéf;Cuvée;Millésime;Carton;Prix carton HT\nA1;Meursault;2019;6;270,00\nA2;Meursault Tessons;2019;6;570,00\n"

const testMapping = `{
	"supplier": {
		"first_name": null,
		"last_name": null,
		"company": "Domaine Roulot",
		"job_title": null,
		"emails": ["CONTACT@roulot.fr"],
		"phone_numbers": [],
		"website": null,
		"address": null,
		"notes": null
	},
	"columns": [
		{"source": "Réf", "field": "supplier_sku"},
		{"source": "Cuvée", "field": "product_name"},
		{"source": "Millésime", "field": "vintage"},
		{"source": "Carton", "field": "case_quantity"},
		{"source": "Prix carton HT", "field": "net_price"},
		{"source": "Not a column", "field": "producer"}
	],
	"currency": "EUR",
	"price_basis": "case",
	"tax_included": false
}`

func TestServicePriceList(t *testing.T) {
	tests := []struct{
		name							string
		contacts					*mockContacts
		mergeInto					string
		expectedCreated		int
		expectedMerged		int
		expectedResultID	string
	} {
		{
			name: "new_supplier",
			contacts: &mockContacts{},
			expectedCreated: 1,
			expectedResultID: "people/new",
		},
		{
			name: "known_supplier",
			contacts: &mockContacts{duplicate: &contact.Duplicate{ID: "people/c1", Reason: contact.ReasonEmail}},
			mergeInto: "people/c1",
			expectedMerged: 1,
			expectedResultID: "people/c1",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			model := &mockLlm{content: testMapping}
			service := newTestService(t, model, test.contacts)
			id := createPriceListJob(t, service)

			service.run(t.Context(), id)

			// The model sees the letterhead and the sample rows.
			if text := model.requests[0].Text; !strings.Contains(text, "contact@roulot.fr") {
				t.Fatalf("unexpected model input, %s", text)
			}

			detail, err := service.GetDetail(t.Context(), id)
			if err != nil {
				t.Fatalf("unexpected err, %v", err)
			}

			if detail.Job.Status != StatusReview {
				t.Fatalf("unexpected status, %s got %s (%s)", StatusReview, detail.Job.Status, detail.Job.Error)
			}

			if detail.Job.Title() != "Domaine Roulot" || detail.Visit.Supplier.Email() != "contact@roulot.fr" {
				t.Fatalf("unexpected supplier, %+v", detail.Visit.Supplier)
			}

			if _, ok := detail.Visit.PriceLists[0].Mapping.Fields["Not a column"]; ok {
				t.Fatal("unexpected mapping of a column that is not in the file")
			}

			list := detail.Lists[0]
			if list.Preview == nil || list.Preview.Summary.New != 2 {
				t.Fatalf("unexpected preview, %+v (%s)", list.Preview, list.MappingError)
			}

			// 270 per case of 6 is 45 per bottle.
			if price := list.Preview.Changes[0].PriceMicros; price != 45_000_000 {
				t.Fatalf("unexpected bottle price, 45000000 got %d", price)
			}

			saved, err := service.Save(t.Context(), id, *detail.Visit, test.mergeInto)
			if err != nil {
				t.Fatalf("unexpected err, %v", err)
			}

			if saved.Status != StatusCompleted || saved.ResultID != test.expectedResultID {
				t.Fatalf("unexpected saved job, %s %s got %s %s", StatusCompleted, test.expectedResultID, saved.Status, saved.ResultID)
			}

			if test.contacts.created != test.expectedCreated || test.contacts.merged != test.expectedMerged {
				t.Fatalf("unexpected contact writes, %d %d got %d %d", test.expectedCreated, test.expectedMerged, test.contacts.created, test.contacts.merged)
			}

			if url := resultURL(&saved); url != "/catalogue?q=Domaine+Roulot" {
				t.Fatalf("unexpected result url, %s", url)
			}

			if summary := saved.Visit().PriceLists[0].Summary; summary == nil || summary.New != 2 {
				t.Fatalf("unexpected summary, 2 new got %+v", summary)
			}
		})
	}
}

// A mapping without a price changes nothing: no contact and no job status.
func TestServiceSaveInvalidMapping(t *testing.T) {
	contacts := &mockContacts{}
	service := newTestService(t, &mockLlm{content: testMapping}, contacts)
	id := createPriceListJob(t, service)
	service.run(t.Context(), id)

	job, err := service.GetJob(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	visit := job.Visit()
	visit.PriceLists[0].Mapping = product.Mapping{
		Fields: map[string]string{"Cuvée": product.FieldName},
		Currency: "EUR",
		PriceBasis: product.BasisBottle,
	}

	_, err = service.Save(t.Context(), id, visit, "")
	if !errors.Is(err, product.ErrMissingPrice) {
		t.Fatalf("unexpected err, %v got %v", product.ErrMissingPrice, err)
	}

	if contacts.created != 0 {
		t.Fatalf("unexpected contact created, 0 got %d", contacts.created)
	}

	job, err = service.GetJob(t.Context(), id)
	if err != nil || job.Status != StatusReview {
		t.Fatalf("unexpected status, %s got %s (%v)", StatusReview, job.Status, err)
	}
}

// Runs a visit with a price list through the router and the real templates:
// capture, review with the supplier, preview of an edited mapping, rework, import and completed.
func TestHandlerPriceListFlow(t *testing.T) {
	contacts := &mockContacts{}
	database := testutil.NewDatabase(t)
	service := NewService(NewRepository(database), contacts, newProductService(database), newTastingService(database), &mockLlm{content: testMapping}, &mockUsage{})

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, &mockModelSummary{}, &mockLibrary{}))

	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	part, err := writer.CreateFormFile("price_lists", "tarif.csv")
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte(testPriceList))
	writer.Close()

	response := serve(t, mux, http.MethodPost, "/jobs", strings.NewReader(b.String()), writer.FormDataContentType())
	expect(t, response, http.StatusOK, "")

	location := response.Header().Get("HX-Redirect")
	if !strings.HasPrefix(location, "/jobs/") {
		t.Fatalf("unexpected HX-Redirect, /jobs/{id} got %q", location)
	}

	service.drain(t.Context())

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Domaine Roulot")
	expect(t, response, http.StatusOK, `name="p0.map.Prix carton HT"`)
	expect(t, response, http.StatusOK, "tarif.csv")
	expect(t, response, http.StatusOK, "2 new")

	form := url.Values{
		"company": {"Domaine Roulot"},
		"emails": {"contact@roulot.fr"},
		"merge_into": {""},
		"p0.currency": {"EUR"},
		"p0.price_basis": {"case"},
		"p0.map.Réf": {"supplier_sku"},
		"p0.map.Cuvée": {"product_name"},
		"p0.map.Millésime": {"vintage"},
		"p0.map.Carton": {"case_quantity"},
		"p0.map.Prix carton HT": {"ignore"},
	}

	// The preview shows the mapping error and saves nothing.
	response = serve(t, mux, http.MethodPost, location + "/preview", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusOK, "MISSING_PRICE")

	response = serve(t, mux, http.MethodPost, location, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusUnprocessableEntity, "MISSING_PRICE")

	if contacts.created != 0 {
		t.Fatalf("unexpected contact created, 0 got %d", contacts.created)
	}

	// A rework without a note asks for one. With a note, the job waits for the worker.
	response = serve(t, mux, http.MethodPost, location + "/rework", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusUnprocessableEntity, "MISSING_NOTE")

	form.Set("note", "The price is the column Prix carton HT.")
	response = serve(t, mux, http.MethodPost, location + "/rework", strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusOK, "")

	if got := response.Header().Get("HX-Redirect"); got != location {
		t.Fatalf("unexpected HX-Redirect, %s got %s", location, got)
	}

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Waiting in the queue")

	service.drain(t.Context())

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "The price is the column Prix carton HT.")
	expect(t, response, http.StatusOK, "2 new")
	form.Del("note")

	form.Set("p0.map.Prix carton HT", "net_price")
	response = serve(t, mux, http.MethodPost, location, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusOK, "")

	expectedLocation := `{"path":"/catalogue?q=Domaine+Roulot","target":"#main","select":"#main","swap":"outerHTML"}`
	if got := response.Header().Get("HX-Location"); got != expectedLocation {
		t.Fatalf("unexpected HX-Location, %s got %s", expectedLocation, got)
	}

	if contacts.created != 1 {
		t.Fatalf("unexpected contact created, 1 got %d", contacts.created)
	}

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Visit saved.")
	expect(t, response, http.StatusOK, "2 new")
	expect(t, response, http.StatusOK, `href="/catalogue?q=Domaine&#43;Roulot"`)
}

// A rework sends the corrections and the note with the same small input, and nothing else.
// The card and the tastings are not read again.
func TestServiceRework(t *testing.T) {
	model := &mockLlm{content: testMapping}
	contacts := &mockContacts{}
	service := newTestService(t, model, contacts)
	id := createPriceListJob(t, service)
	service.run(t.Context(), id)

	job, err := service.GetJob(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	// The user corrects the supplier by hand and explains it in the note.
	visit := job.Visit()
	visit.Supplier = contact.Contact{Company: "Cave Lafayette"}
	visit.Note = " "
	note := "The supplier is Cave Lafayette, the importer. Roulot is only the producer."

	if err := service.Rework(t.Context(), id, visit); !errors.Is(err, ErrMissingNote) {
		t.Fatalf("unexpected err, %v got %v", ErrMissingNote, err)
	}

	visit.Note = note
	if err := service.Rework(t.Context(), id, visit); err != nil {
		t.Fatalf("unexpected err, %v", err)
	}

	waiting, err := service.GetDetail(t.Context(), id)
	if err != nil || waiting.Job.Status != StatusQueued || waiting.Lists != nil {
		t.Fatalf("unexpected waiting job, %s with lists %v (%v)", waiting.Job.Status, waiting.Lists, err)
	}

	contacts.duplicate = &contact.Duplicate{ID: "people/c9", Company: "Cave Lafayette", Reason: contact.ReasonCompany}
	service.run(t.Context(), id)

	if len(model.requests) != 2 {
		t.Fatalf("unexpected model requests, 2 got %d", len(model.requests))
	}

	first, second := model.requests[0].Text, model.requests[1].Text
	for _, part := range []string{"<review_note>", note, "<current_result>", `"company":"Cave Lafayette"`, `{"source":"Prix carton HT","field":"net_price"}`} {
		if !strings.Contains(second, part) {
			t.Fatalf("unexpected rework input, %q not in %s", part, second)
		}
	}

	if !strings.HasPrefix(second, first) {
		t.Fatalf("unexpected rework input, the first input must stay the same\n%s\n%s", first, second)
	}

	reworked, err := service.GetDetail(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}

	if reworked.Job.Status != StatusReview || reworked.Visit.Note != note {
		t.Fatalf("unexpected reworked job, %s %q", reworked.Job.Status, reworked.Visit.Note)
	}

	if reworked.Duplicate == nil || reworked.Duplicate.ID != "people/c9" {
		t.Fatalf("unexpected duplicate, people/c9 got %v", reworked.Duplicate)
	}
}

// A visit without a price list has nothing to rework.
func TestServiceReworkWithoutPriceList(t *testing.T) {
	service := newTestService(t, &mockLlm{content: testContent}, &mockContacts{})
	job := createTestJob(t, service)
	service.run(t.Context(), job.ID)

	if err := service.Rework(t.Context(), job.ID, Visit{Note: "Fix the supplier."}); !errors.Is(err, ErrMissingFile) {
		t.Fatalf("unexpected err, %v got %v", ErrMissingFile, err)
	}
}

// Creates a visit with one price list and returns its id.
func createPriceListJob(t *testing.T, service *Service) string {
	t.Helper()

	job, err := service.Create(t.Context(), Capture{
		PriceLists: []Upload{{Name: "tarif.csv", MimeType: "text/plain; charset=utf-8", Data: []byte(testPriceList)}},
	})
	if err != nil {
		t.Fatal(err)
	}

	return job.ID
}
