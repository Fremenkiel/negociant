package job

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/testutil"
	"github.com/fremenkiel/negociant/internal/ui"
	"github.com/fremenkiel/negociant/internal/usage"
)

// Runs a visit with a business card through the router and the real templates:
// capture, wait, review, save and completed.
func TestHandlerFlow(t *testing.T) {
	contacts := &mockContacts{duplicate: &contact.Duplicate{ID: "people/c1", Name: "Ada Lovelace", Reason: contact.ReasonEmail}}
	database := testutil.NewDatabase(t)
	usageService := usage.NewService(
		usage.New(database),
		&mockModel{},
		map[string]usage.Price{"mistral-small-latest": {Input: 0.1, Output: 0.3}},
		1,
		)
	service := NewService(NewRepository(database), contacts, newProductService(database), newTastingService(database), &mockLlm{content: testContent}, usageService)

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, usageService, &mockLibrary{}))

	response := serve(t, mux, http.MethodGet, "/capture", nil, "")
	expect(t, response, http.StatusOK, "Business card")
	expect(t, response, http.StatusOK, `name="price_lists"`)
	expect(t, response, http.StatusOK, `name="notes"`)
	expect(t, response, http.StatusOK, `name="bottles"`)

	body, contentType := captureForm(t, "card.png", testImage, testImage)
	response = serve(t, mux, http.MethodPost, "/jobs", body, contentType)
	expect(t, response, http.StatusOK, "")

	location := response.Header().Get("HX-Redirect")
	if !strings.HasPrefix(location, "/jobs/") {
		t.Fatalf("unexpected HX-Redirect, /jobs/{id} got %q", location)
	}
	id := strings.TrimPrefix(location, "/jobs/")

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Waiting in the queue")

	response = serve(t, mux, http.MethodGet, location + "/status", nil, "")
	expect(t, response, http.StatusOK, "job-" + id)

	service.drain(t.Context())

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Existing contact found")
	expect(t, response, http.StatusOK, "ada@domaine.fr")
	expect(t, response, http.StatusOK, contact.ExtractPromptVersion)
	expect(t, response, http.StatusOK, "1000 in · 100 out")

	expect(t, response, http.StatusOK, location + "/files/2")

	// A visit without a price list has nothing to rework and no tasting.
	if body := response.Body.String(); strings.Contains(body, "Rework") || strings.Contains(body, "Tasted wines") {
		t.Fatalf("unexpected price list or tasting fields, %s", body)
	}

	response = serve(t, mux, http.MethodGet, location + "/files/1", nil, "")
	expect(t, response, http.StatusOK, "PNG")

	response = serve(t, mux, http.MethodGet, location + "/files/99", nil, "")
	expect(t, response, http.StatusNotFound, "")

	invalid := url.Values{"emails": {"not-an-email"}}
	response = serve(t, mux, http.MethodPost, location, strings.NewReader(invalid.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusUnprocessableEntity, "not a valid email address")

	valid := url.Values{"first_name": {"Ada"}, "emails": {"ada@domaine.fr"}, "merge_into": {"people/c1"}}
	response = serve(t, mux, http.MethodPost, location, strings.NewReader(valid.Encode()), "application/x-www-form-urlencoded")
	expect(t, response, http.StatusOK, "")

	expectedLocation := `{"path":"/contacts/c1","target":"#main","select":"#main","swap":"outerHTML"}`
	if got := response.Header().Get("HX-Location"); got != expectedLocation {
		t.Fatalf("unexpected HX-Location, %s got %s", expectedLocation, got)
	}

	expectedTrigger := `{"toast":{"kind":"success","message":"Visit saved."}}`
	if got := response.Header().Get("HX-Trigger"); got != expectedTrigger {
		t.Fatalf("unexpected HX-Trigger, %s got %s", expectedTrigger, got)
	}

	if contacts.merged != 1 {
		t.Fatalf("unexpected merge count, 1 got %d", contacts.merged)
	}

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusOK, "Visit saved.")
	expect(t, response, http.StatusOK, `href="/contacts/c1"`)

	// A full page, because only the page has the usage panel.
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/inbox", nil))
	expect(t, response, http.StatusOK, "$0.0001")

	response = serve(t, mux, http.MethodGet, "/jobs/rows/email", nil, "")
	expect(t, response, http.StatusOK, `name="emails"`)

	response = serve(t, mux, http.MethodPost, location + "/discard", nil, "")
	expect(t, response, http.StatusOK, "")

	response = serve(t, mux, http.MethodGet, location, nil, "")
	expect(t, response, http.StatusNotFound, "NOT_FOUND")
}

func TestHandlerCreateInvalid(t *testing.T) {
	service := newTestService(t, &mockLlm{content: testContent}, &mockContacts{})

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, &mockModelSummary{}, &mockLibrary{}))

	body, contentType := captureForm(t, "card.pdf", []byte("%PDF-1.7"), nil)
	response := serve(t, mux, http.MethodPost, "/jobs", body, contentType)
	expect(t, response, http.StatusUnprocessableEntity, "not a JPEG, PNG, GIF or WebP image")
}

// A saved visit with only a card opens the contact page. htmx gets HX-Location and the toast in HX-Trigger.
// A form without JavaScript gets a 303 redirect. A second save goes back to the job.
func TestHandlerSave(t *testing.T) {
	tests := []struct{
		name,
		mergeInto					string
		htmx,
		saveTwice					bool
		expectedStatus		int
		expectedLocation,
		expectedHeader,
		expectedToast			string
	} {
		{
			name: "htmx_create",
			htmx: true,
			expectedStatus: http.StatusOK,
			expectedHeader: "HX-Location",
			expectedLocation: `"path":"/contacts/new"`,
			expectedToast: "Visit saved.",
		},
		{
			name: "htmx_merge",
			mergeInto: "people/c1",
			htmx: true,
			expectedStatus: http.StatusOK,
			expectedHeader: "HX-Location",
			expectedLocation: `"path":"/contacts/c1"`,
			expectedToast: "Visit saved.",
		},
		{
			name: "without_htmx",
			htmx: false,
			expectedStatus: http.StatusSeeOther,
			expectedHeader: "Location",
			expectedLocation: "/contacts/new",
		},
		{
			name: "saved_before",
			htmx: true,
			saveTwice: true,
			expectedStatus: http.StatusOK,
			expectedHeader: "HX-Redirect",
			expectedLocation: "/jobs/",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := newTestService(t, &mockLlm{content: testContent}, &mockContacts{})

			mux := http.NewServeMux()
			NewRouter(mux, NewHandler(ui.NewRenderer(), service, &mockModelSummary{}, &mockLibrary{}))

			job := createTestJob(t, service)
			service.run(t.Context(), job.ID)

			form := url.Values{"first_name": {"Ada"}, "merge_into": {test.mergeInto}}

			if test.saveTwice {
				if _, err := service.Save(t.Context(), job.ID, Visit{Supplier: contact.Contact{FirstName: "Ada"}}, ""); err != nil {
					t.Fatal(err)
				}
			}

			r := httptest.NewRequest(http.MethodPost, "/jobs/" + job.ID, strings.NewReader(form.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if test.htmx {
				r.Header.Set("HX-Request", "true")
			}

			response := httptest.NewRecorder()
			mux.ServeHTTP(response, r)

			if response.Code != test.expectedStatus {
				t.Fatalf("unexpected status code, %d got %d: %s", test.expectedStatus, response.Code, response.Body.String())
			}

			if got := response.Header().Get(test.expectedHeader); !strings.Contains(got, test.expectedLocation) {
				t.Fatalf("unexpected %s, %s got %s", test.expectedHeader, test.expectedLocation, got)
			}

			if got := response.Header().Get("HX-Trigger"); !strings.Contains(got, test.expectedToast) {
				t.Fatalf("unexpected HX-Trigger, %s got %s", test.expectedToast, got)
			}
		})
	}
}

// The first page links to the older jobs, and the older page links back to the newest.
func TestHandlerInboxPages(t *testing.T) {
	service := newTestService(t, &mockLlm{content: testContent}, &mockContacts{})
	for range pageSize + 1 {
		createTestJob(t, service)
	}

	mux := http.NewServeMux()
	NewRouter(mux, NewHandler(ui.NewRenderer(), service, &mockModelSummary{}, &mockLibrary{}))

	response := serve(t, mux, http.MethodGet, "/inbox?status=queued", nil, "")
	expect(t, response, http.StatusOK, "/inbox?before=")
	expect(t, response, http.StatusOK, "Older jobs")

	_, next, err := service.GetPage(t.Context(), StatusQueued, "")
	if err != nil {
		t.Fatal(err)
	}

	response = serve(t, mux, http.MethodGet, "/inbox?status=queued&before=" + next, nil, "")
	expect(t, response, http.StatusOK, "Newest jobs")

	if strings.Contains(response.Body.String(), "Older jobs") {
		t.Fatalf("unexpected older link on the last page")
	}
}

func serve(t *testing.T, mux *http.ServeMux, method, target string, body *strings.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()

	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, body)
	}

	r.Header.Set("HX-Request", "true")
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, r)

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

// A visit with the front of the card. A nil back leaves the back out.
func captureForm(t *testing.T, name string, front, back []byte) (*strings.Reader, string) {
	t.Helper()

	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	writer.WriteField("context", "Met in Beaune.")

	part, err := writer.CreateFormFile("cards", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(front)

	if back != nil {
		part, err := writer.CreateFormFile("cards", "back.png")
		if err != nil {
			t.Fatal(err)
		}
		part.Write(back)
	}

	writer.Close()

	return strings.NewReader(b.String()), writer.FormDataContentType()
}

type mockModel struct {}

func (m *mockModel) Model() string { return "mistral-small-latest" }

type mockModelSummary struct {}

func (m *mockModelSummary) Today(ctx context.Context) (*usage.Summary, error) {
	return &usage.Summary{Model: "mistral-small-latest"}, nil
}

type mockLibrary struct {}

func (m *mockLibrary) Collections(ctx context.Context) ([]library.Collection, error) {
	return []library.Collection{
		{Key: library.KeyContacts, Label: "Contacts", Href: "/contacts", Count: 2},
	}, nil
}
