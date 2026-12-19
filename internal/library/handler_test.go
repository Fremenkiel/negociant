package library

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/ui"
)

// Renders the library through the router and the real templates.
func TestHandlerIndex(t *testing.T) {
	tests := []struct{
		name							string
		contacts					*mockContacts
		expectedStatus		int
		expectedBody			string
	} {
		{
			name: "library",
			contacts: &mockContacts{count: 12},
			expectedStatus: http.StatusOK,
			expectedBody: `<span class="collection__count mono">12</span>`,
		},
		{
			name: "google_error",
			contacts: &mockContacts{err: errGoogle},
			expectedStatus: http.StatusInternalServerError,
			expectedBody: "INTERNAL_SERVER_ERROR",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mux := http.NewServeMux()
			NewRouter(mux, NewHandler(ui.NewRenderer(), NewService(test.contacts, &mockContacts{count: 3}), &mockJobs{}))

			request := httptest.NewRequest(http.MethodGet, "/library", nil)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)

			if test.expectedStatus != response.Code {
				t.Fatalf("unexpected status, %d got %d", test.expectedStatus, response.Code)
			}

			if !strings.Contains(response.Body.String(), test.expectedBody) {
				t.Fatalf("unexpected body, want %q in %s", test.expectedBody, response.Body.String())
			}
		})
	}
}

type mockJobs struct {}

func (m *mockJobs) CountJobs(ctx context.Context, status string) (int, error) {
	return 0, nil
}
