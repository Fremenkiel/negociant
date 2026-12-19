package contact

import "testing"

func TestContactNormalize(t *testing.T) {
	contact := Contact{
		FirstName: "  Ada ",
		Emails: []string{" ADA@domaine.fr", "ada@domaine.fr", ""},
		PhoneNumbers: []string{"03 80 12 34 56", "+33 3 80 12 34 56", " "},
	}

	contact.Normalize()

	expected := Contact{
		FirstName: "Ada",
		Emails: []string{"ada@domaine.fr"},
		PhoneNumbers: []string{"03 80 12 34 56"},
	}

	if !equalContact(expected, contact) {
		t.Fatalf("unexpected contact, %v got %v", expected, contact)
	}
}

func TestContactMerge(t *testing.T) {
	tests := []struct{
		name							string
		existing,
		contact,
		expectedResponse	Contact
	} {
		{
			name: "keeps_existing_values",
			existing: Contact{
				ID: "people/c1",
				FirstName: "Ada",
				Company: "Domaine Lovelace",
				Emails: []string{"ada@domaine.fr"},
			},
			contact: Contact{
				FirstName: "Adah",
				LastName: "Lovelace",
				Company: "Lovelace SARL",
				Emails: []string{"ADA@domaine.fr", "export@domaine.fr"},
				PhoneNumbers: []string{"+33 3 80 12 34 56"},
			},
			expectedResponse: Contact{
				ID: "people/c1",
				FirstName: "Ada",
				LastName: "Lovelace",
				Company: "Domaine Lovelace",
				Emails: []string{"ada@domaine.fr", "export@domaine.fr"},
				PhoneNumbers: []string{"+33 3 80 12 34 56"},
			},
		},
		{
			name: "adds_notes",
			existing: Contact{
				Notes: "Met in Beaune.",
			},
			contact: Contact{
				Notes: "Responsible for export.",
			},
			expectedResponse: Contact{
				Notes: "Met in Beaune.\n\nResponsible for export.",
			},
		},
		{
			name: "same_notes",
			existing: Contact{
				Notes: "Met in Beaune. Responsible for export.",
			},
			contact: Contact{
				Notes: "Responsible for export.",
			},
			expectedResponse: Contact{
				Notes: "Met in Beaune. Responsible for export.",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := test.existing.Merge(test.contact)

			if !equalContact(test.expectedResponse, response) {
				t.Fatalf("unexpected response, %v got %v", test.expectedResponse, response)
			}
		})
	}
}
