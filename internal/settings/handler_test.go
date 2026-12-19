package settings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/testutil"
	"github.com/fremenkiel/negociant/internal/ui"
	"github.com/fremenkiel/negociant/internal/usage"
)

// Renders the settings through the router and the real templates.
func TestHandler(t *testing.T) {
	tests := []struct{
		name,
		method,
		model						string
		htmx						bool
		expectedStatus	int
		expectedBody		[]string
	} {
		{
			name: "page",
			method: http.MethodGet,
			expectedStatus: http.StatusOK,
			expectedBody: []string{
				`value="mistral-small-latest" checked`,
				"$0.10 in · $0.30 out per 1M tokens",
				"No price in LLM_PRICES",
				"Google Contacts",
			},
		},
		{
			name: "save",
			method: http.MethodPost,
			model: "mistral-medium-latest",
			expectedStatus: http.StatusOK,
			expectedBody: []string{
				`value="mistral-medium-latest" checked`,
				`<div class="toast toast--success" role="status">Settings saved. The next extraction uses mistral-medium-latest.</div>`,
			},
		},
		{
			name: "save_htmx",
			method: http.MethodPost,
			model: "mistral-medium-latest",
			htmx: true,
			expectedStatus: http.StatusOK,
			expectedBody: []string{`<div id="toasts" hx-swap-oob="beforeend">`},
		},
		{
			name: "invalid_model",
			method: http.MethodPost,
			model: "gpt-5",
			expectedStatus: http.StatusUnprocessableEntity,
			expectedBody: []string{
				"Choose one of the models in the list.",
				`value="mistral-small-latest" checked`,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			database := testutil.NewDatabase(t)
			llmService := llm.NewService(nil, models)
			usageService := usage.NewService(usage.New(database), llmService, map[string]usage.Price{
				"mistral-small-latest": {Input: 0.1, Output: 0.3},
			}, 1)
			service := NewService(New(database), llmService)

			mux := http.NewServeMux()
			NewRouter(mux, NewHandler(ui.NewRenderer(), service, usageService, &mockJobs{}, library.NewService(&mockContacts{}, &mockContacts{})))

			form := url.Values{"model": {test.model}}
			request := httptest.NewRequest(test.method, "/settings", strings.NewReader(form.Encode()))
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if test.htmx {
				request.Header.Set("HX-Request", "true")
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)

			if test.expectedStatus != response.Code {
				t.Fatalf("unexpected status, %d got %d", test.expectedStatus, response.Code)
			}

			for _, body := range test.expectedBody {
				if !strings.Contains(response.Body.String(), body) {
					t.Fatalf("unexpected body, want %q in %s", body, response.Body.String())
				}
			}
		})
	}
}

type mockJobs struct {}

func (m *mockJobs) CountJobs(ctx context.Context, status string) (int, error) {
	return 0, nil
}

type mockContacts struct {}

func (m *mockContacts) Count(ctx context.Context) (int, error) {
	return 0, nil
}
