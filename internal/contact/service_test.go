package contact

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

var errNotFound = errors.New("not found")

func TestServiceSearch(t *testing.T) {
	tests := []struct{
		name							string
		query							string
		expectedLen				int
		expectedError			error
	} {
		{
			name: "search",
			query: "ada",
			expectedLen: 1,
			expectedError: nil,
		},
		{
			name: "empty_query",
			query: " ",
			expectedLen: 0,
			expectedError: ErrEmptyQuery,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(
				NewMockContacts(),
				)

			response, err := service.Search(t.Context(), test.query)
			if test.expectedError != err {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if test.expectedLen != len(response) {
				t.Fatalf("unexpected response len, %d got %d", test.expectedLen, len(response))
			}
		})
	}
}

func TestServiceList(t *testing.T) {
	service := NewService(NewMockContacts())

	response, total, err := service.List(t.Context())
	if err != nil {
		t.Fatalf("unexpected err, got %v", err)
	}

	if len(response) != 5 || total != 5 {
		t.Fatalf("unexpected response, 5 contacts got %d of %d", len(response), total)
	}

	count, err := service.Count(t.Context())
	if err != nil || count != 5 {
		t.Fatalf("unexpected count, 5 got %d (%v)", count, err)
	}
}

// The count is kept, and a new contact makes the next Count ask again.
func TestServiceCount(t *testing.T) {
	repo := NewMockContacts()
	service := NewService(repo)

	tests := []struct{
		name					string
		change				func()
		expectedCount	int
	} {
		{
			name: "first",
			change: func() {},
			expectedCount: 5,
		},
		{
			name: "kept",
			change: func() { repo.contacts = append(repo.contacts, Contact{FirstName: "Outside"}) },
			expectedCount: 5,
		},
		{
			name: "reset_by_create",
			change: func() { service.Create(t.Context(), Contact{FirstName: "New"}) },
			expectedCount: 7,
		},
	}

	for _, test := range tests {
		test.change()

		count, err := service.Count(t.Context())
		if err != nil || count != test.expectedCount {
			t.Fatalf("%s: unexpected count, %d got %d (%v)", test.name, test.expectedCount, count, err)
		}
	}
}

func TestServiceLookup(t *testing.T) {
	tests := []struct{
		name							string
		contact						Contact
		expectedResponse	*Duplicate
		expectedError			error
	} {
		{
			name: "same_email",
			contact: Contact{
				FirstName: "Someone",
				Emails: []string{"ADA@domaine.fr"},
			},
			expectedResponse: &Duplicate{
				ID: "people/c1",
				Name: "Ada Lovelace",
				Company: "Domaine Lovelace",
				Email: "ada@domaine.fr",
				Reason: ReasonEmail,
			},
			expectedError: nil,
		},
		{
			name: "same_phone",
			contact: Contact{
				PhoneNumbers: []string{"+33 3 80 12 34 56"},
			},
			expectedResponse: &Duplicate{
				ID: "people/c1",
				Name: "Ada Lovelace",
				Company: "Domaine Lovelace",
				Email: "ada@domaine.fr",
				Reason: ReasonPhone,
			},
			expectedError: nil,
		},
		{
			name: "same_name",
			contact: Contact{
				FirstName: "Charles",
				LastName: "Babbage",
			},
			expectedResponse: &Duplicate{
				ID: "people/c2",
				Name: "Charles Babbage",
				Company: "Maison Babbage",
				Email: "",
				Reason: ReasonName,
			},
			expectedError: nil,
		},
		{
			name: "same_name_other_company",
			contact: Contact{
				FirstName: "Charles",
				LastName: "Babbage",
				Company: "Another House",
			},
			expectedResponse: nil,
			expectedError: nil,
		},
		{
			name: "company_to_company",
			contact: Contact{
				Company: "CAVE LAFAYETTE",
			},
			expectedResponse: &Duplicate{
				ID: "people/c3",
				Name: "",
				Company: "Cave Lafayette",
				Email: "",
				Reason: ReasonCompany,
			},
			expectedError: nil,
		},
		{
			name: "company_to_employee",
			contact: Contact{
				Company: "Maison Babbage",
			},
			expectedResponse: &Duplicate{
				ID: "people/c2",
				Name: "Charles Babbage",
				Company: "Maison Babbage",
				Email: "",
				Reason: ReasonEmployee,
			},
			expectedError: nil,
		},
		{
			name: "company_prefers_employee",
			contact: Contact{
				Company: "DOMAINE ÉMILE GASTEILLE",
			},
			expectedResponse: &Duplicate{
				ID: "people/c5",
				Name: "Nicolas Guidard",
				Company: "Domaine Émile Gasteille",
				Email: "info@domaine-emile-gasteille.com",
				Reason: ReasonEmployee,
			},
			expectedError: nil,
		},
		{
			name: "person_to_company",
			contact: Contact{
				FirstName: "Grace",
				LastName: "Hopper",
				Company: "Cave Lafayette",
			},
			expectedResponse: &Duplicate{
				ID: "people/c3",
				Name: "",
				Company: "Cave Lafayette",
				Email: "",
				Reason: ReasonCompany,
			},
			expectedError: nil,
		},
		{
			name: "colleague",
			contact: Contact{
				FirstName: "Ada",
				LastName: "Byron",
				Company: "Maison Babbage",
			},
			expectedResponse: nil,
			expectedError: nil,
		},
		{
			name: "no_match",
			contact: Contact{
				FirstName: "Grace",
				LastName: "Hopper",
				Emails: []string{"grace@navy.mil"},
			},
			expectedResponse: nil,
			expectedError: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(
				NewMockContacts(),
				)

			response, err := service.Lookup(t.Context(), test.contact)
			if test.expectedError != err {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if test.expectedResponse == nil {
				if response != nil {
					t.Fatalf("unexpected response, nil got %v", response)
				}
				return
			}

			if response == nil || *test.expectedResponse != *response {
				t.Fatalf("unexpected response, %v got %v", test.expectedResponse, response)
			}
		})
	}
}

func TestServiceCreate(t *testing.T) {
	repo := NewMockContacts()
	service := NewService(repo)

	id, err := service.Create(t.Context(), Contact{FirstName: "Grace", LastName: "Hopper"})
	if err != nil {
		t.Fatalf("unexpected err, %v", err)
	}

	if id != "people/c6" {
		t.Fatalf("unexpected id, people/c6 got %s", id)
	}

	if len(repo.contacts) != 6 {
		t.Fatalf("unexpected contact count, 6 got %d", len(repo.contacts))
	}
}

func TestServiceMerge(t *testing.T) {
	tests := []struct{
		name							string
		id								string
		contact						Contact
		expectedResponse	Contact
		expectedError			error
	} {
		{
			name: "merge",
			id: "people/c1",
			contact: Contact{
				FirstName: "Ada",
				JobTitle: "Export Manager",
				Emails: []string{"ada@domaine.fr", "export@domaine.fr"},
				PhoneNumbers: []string{"+33 3 80 12 34 56"},
			},
			expectedResponse: Contact{
				ID: "people/c1",
				FirstName: "Ada",
				LastName: "Lovelace",
				Company: "Domaine Lovelace",
				JobTitle: "Export Manager",
				Emails: []string{"ada@domaine.fr", "export@domaine.fr"},
				PhoneNumbers: []string{"03 80 12 34 56"},
			},
			expectedError: nil,
		},
		{
			name: "unknown_contact",
			id: "people/c9",
			contact: Contact{FirstName: "Ada"},
			expectedResponse: Contact{},
			expectedError: errNotFound,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := NewMockContacts()
			service := NewService(repo)

			if err := service.Merge(t.Context(), test.id, test.contact); !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if test.expectedError != nil {
				return
			}

			response, _ := repo.Get(t.Context(), test.id)
			if !equalContact(test.expectedResponse, response) {
				t.Fatalf("unexpected response, %v got %v", test.expectedResponse, response)
			}
		})
	}
}

func equalContact(a, b Contact) bool {
	return a.ID == b.ID &&
		a.FirstName == b.FirstName &&
		a.LastName == b.LastName &&
		a.Company == b.Company &&
		a.JobTitle == b.JobTitle &&
		slices.Equal(a.Emails, b.Emails) &&
		slices.Equal(a.PhoneNumbers, b.PhoneNumbers) &&
		a.Website == b.Website &&
		a.Address == b.Address &&
		a.Notes == b.Notes
}

type mockContacts struct {
	contacts []Contact
}

var _ repository = (*mockContacts)(nil)

func NewMockContacts() *mockContacts {
	return &mockContacts{
		contacts: []Contact{
			{
				ID: "people/c1",
				FirstName: "Ada",
				LastName: "Lovelace",
				Company: "Domaine Lovelace",
				Emails: []string{"ada@domaine.fr"},
				PhoneNumbers: []string{"03 80 12 34 56"},
			},
			{
				ID: "people/c2",
				FirstName: "Charles",
				LastName: "Babbage",
				Company: "Maison Babbage",
			},
			{
				ID: "people/c3",
				Company: "Cave Lafayette",
			},
			{
				ID: "people/c4",
				Company: "Domaine Émile Gasteille",
			},
			{
				ID: "people/c5",
				FirstName: "Nicolas",
				LastName: "Guidard",
				Company: "Domaine Émile Gasteille",
				Emails: []string{"info@domaine-emile-gasteille.com"},
			},
		},
	}
}

// Like Google, every contact that has any field with the query matches.
func (r *mockContacts) Search(ctx context.Context, query string) ([]Contact, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	query = strings.ToLower(query)

	var response []Contact
	for _, c := range r.contacts {
		fields := append([]string{c.Name(), c.Company}, c.Emails...)
		for _, field := range fields {
			if strings.Contains(strings.ToLower(field), query) {
				response = append(response, c)
				break
			}
		}

		if c.HasPhone(query) {
			response = append(response, c)
		}
	}

	return response, nil
}

func (r *mockContacts) List(ctx context.Context, size int) ([]Contact, int, error) {
	if ctx.Err() != nil {
		return nil, 0, ctx.Err()
	}

	return r.contacts[:min(size, len(r.contacts))], len(r.contacts), nil
}

func (r *mockContacts) Get(ctx context.Context, id string) (Contact, error) {
	for _, c := range r.contacts {
		if c.ID == id {
			return c, nil
		}
	}

	return Contact{}, errNotFound
}

func (r *mockContacts) Create(ctx context.Context, contact Contact) (string, error) {
	contact.ID = fmt.Sprintf("people/c%d", len(r.contacts) + 1)
	r.contacts = append(r.contacts, contact)

	return contact.ID, nil
}

func (r *mockContacts) Update(ctx context.Context, contact Contact) error {
	for i := range r.contacts {
		if r.contacts[i].ID == contact.ID {
			r.contacts[i] = contact
			return nil
		}
	}

	return errNotFound
}
