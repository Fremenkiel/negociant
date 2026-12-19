package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
)

func TestIsFragment(t *testing.T) {
	tests := []struct{
		name							string
		headers						map[string]string
		expectedResponse	bool
	} {
		{
			name: "normal",
			headers: map[string]string{},
			expectedResponse: false,
		},
		{
			name: "htmx",
			headers: map[string]string{"HX-Request": "true", "HX-Target": "queue"},
			expectedResponse: true,
		},
		{
			name: "boosted",
			headers: map[string]string{"HX-Request": "true", "HX-Boosted": "true"},
			expectedResponse: false,
		},
		{
			name: "location",
			headers: map[string]string{"HX-Request": "true", "HX-Target": "main"},
			expectedResponse: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/inbox", nil)
			for key, value := range test.headers {
				r.Header.Set(key, value)
			}

			if got := IsFragment(r); got != test.expectedResponse {
				t.Fatalf("unexpected fragment, %v got %v", test.expectedResponse, got)
			}
		})
	}
}

func TestLocation(t *testing.T) {
	tests := []struct{
		name,
		expectedLocation,
		expectedHxLocation,
		expectedHxTrigger		string
		htmx								bool
		expectedStatus			int
	} {
		{
			name: "htmx",
			htmx: true,
			expectedStatus: http.StatusOK,
			expectedLocation: "",
			expectedHxLocation: `{"path":"/contacts/c1","target":"#main","select":"#main","swap":"outerHTML"}`,
			expectedHxTrigger: `{"toast":{"kind":"success","message":"Contact saved."}}`,
		},
		{
			name: "without_htmx",
			htmx: false,
			expectedStatus: http.StatusSeeOther,
			expectedLocation: "/contacts/c1",
			expectedHxLocation: "",
			expectedHxTrigger: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/jobs/1", nil)
			if test.htmx {
				r.Header.Set("HX-Request", "true")
			}

			w := httptest.NewRecorder()

			if err := Location(w, r, "/contacts/c1", viewmodels.Flash{Kind: "success", Message: "Contact saved."}); err != nil {
				t.Fatalf("unexpected err, %v", err)
			}

			if w.Code != test.expectedStatus {
				t.Fatalf("unexpected status code, %d got %d", test.expectedStatus, w.Code)
			}

			if got := w.Header().Get("Location"); got != test.expectedLocation {
				t.Fatalf("unexpected Location, %s got %s", test.expectedLocation, got)
			}

			if got := w.Header().Get("HX-Location"); got != test.expectedHxLocation {
				t.Fatalf("unexpected HX-Location, %s got %s", test.expectedHxLocation, got)
			}

			if got := w.Header().Get("HX-Trigger"); got != test.expectedHxTrigger {
				t.Fatalf("unexpected HX-Trigger, %s got %s", test.expectedHxTrigger, got)
			}
		})
	}
}
