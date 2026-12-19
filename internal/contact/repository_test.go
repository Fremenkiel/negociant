package contact

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/api/option"
	"google.golang.org/api/people/v1"
)

func TestRepositorySearch(t *testing.T) {
	tests := []struct{
		name							string
		query							string
		status						int
		response					string
		expectedResponse	[]Contact
		expectedError			bool
	} {
		{
			name: "search",
			query: "ada",
			status: http.StatusOK,
			response: `{"results":[{"person":{
				"resourceName":"people/c1",
				"names":[{"givenName":"Ada","familyName":"Lovelace"}],
				"organizations":[{"name":"Domaine Lovelace","title":"Owner"}],
				"emailAddresses":[{"value":"ada@domaine.fr"}],
				"phoneNumbers":[{"value":"03 80 12 34 56"}],
				"urls":[{"value":"https://domaine.fr"}],
				"addresses":[{"formattedValue":"1 Rue, Beaune"}],
				"biographies":[{"value":"Met in Beaune."}]
			}}]}`,
			expectedResponse: []Contact{
				{
					ID: "people/c1",
					FirstName: "Ada",
					LastName: "Lovelace",
					Company: "Domaine Lovelace",
					JobTitle: "Owner",
					Emails: []string{"ada@domaine.fr"},
					PhoneNumbers: []string{"03 80 12 34 56"},
					Website: "https://domaine.fr",
					Address: "1 Rue, Beaune",
					Notes: "Met in Beaune.",
				},
			},
			expectedError: false,
		},
		{
			name: "no_results",
			query: "grace",
			status: http.StatusOK,
			response: `{}`,
			expectedResponse: []Contact{},
			expectedError: false,
		},
		{
			name: "unauthorized",
			query: "ada",
			status: http.StatusUnauthorized,
			response: `{"error":{"code":401,"message":"Unauthorized"}}`,
			expectedResponse: nil,
			expectedError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/people:searchContacts" {
					t.Fatalf("unexpected path, got %s", r.URL.Path)
				}

				if r.URL.Query().Get("query") != test.query {
					t.Fatalf("unexpected query, %s got %s", test.query, r.URL.Query().Get("query"))
				}

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.status)
				w.Write([]byte(test.response))
			}))
			defer server.Close()

			peopleService, err := people.NewService(
				t.Context(),
				option.WithEndpoint(server.URL + "/"),
				option.WithHTTPClient(server.Client()),
				)
			if err != nil {
				t.Fatal(err)
			}

			repository := NewRepository(peopleService)

			response, err := repository.Search(t.Context(), test.query)
			if test.expectedError != (err != nil) {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if len(test.expectedResponse) != len(response) {
				t.Fatalf("unexpected response len, %d got %d", len(test.expectedResponse), len(response))
			}

			for i, expected := range test.expectedResponse {
				got := response[i]

				if expected.ID != got.ID ||
					expected.Name() != got.Name() ||
					expected.Company != got.Company ||
					expected.JobTitle != got.JobTitle ||
					expected.Email() != got.Email() ||
					!got.HasPhone(expected.PhoneNumbers[0]) ||
					expected.Website != got.Website ||
					expected.Address != got.Address ||
					expected.Notes != got.Notes {
					t.Fatalf("unexpected contact, %v got %v", expected, got)
				}
			}
		})
	}
}

func TestRepositoryList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/people/me/connections" {
			t.Fatalf("unexpected path, got %s", r.URL.Path)
		}

		if r.URL.Query().Get("sortOrder") != "LAST_MODIFIED_DESCENDING" {
			t.Fatalf("unexpected sort order, got %s", r.URL.Query().Get("sortOrder"))
		}

		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"totalItems":42,"connections":[{
			"resourceName":"people/c1",
			"names":[{"givenName":"Ada","familyName":"Lovelace"}]
		}]}`))
	}))
	defer server.Close()

	peopleService, err := people.NewService(
		t.Context(),
		option.WithEndpoint(server.URL + "/"),
		option.WithHTTPClient(server.Client()),
		)
	if err != nil {
		t.Fatal(err)
	}

	response, total, err := NewRepository(peopleService).List(t.Context(), 1)
	if err != nil {
		t.Fatalf("unexpected err, got %v", err)
	}

	if total != 42 || len(response) != 1 || response[0].Name() != "Ada Lovelace" {
		t.Fatalf("unexpected response, got %d %v", total, response)
	}
}
