package library

import (
	"context"
	"errors"
	"testing"
)

var errGoogle = errors.New("google error")

func TestServiceCollections(t *testing.T) {
	tests := []struct{
		name							string
		contacts					*mockContacts
		expectedCount			int
		expectedError			error
	} {
		{
			name: "collections",
			contacts: &mockContacts{count: 12},
			expectedCount: 12,
			expectedError: nil,
		},
		{
			name: "google_error",
			contacts: &mockContacts{err: errGoogle},
			expectedCount: 0,
			expectedError: errGoogle,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(test.contacts, &mockContacts{count: 3})

			response, err := service.Collections(t.Context())
			if test.expectedError != err {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if err != nil {
				return
			}

			if response[0].Key != KeyContacts || response[0].Count != test.expectedCount {
				t.Fatalf("unexpected collection, %d got %v", test.expectedCount, response[0])
			}
		})
	}
}

type mockContacts struct {
	count	int
	err		error
}

func (m *mockContacts) Count(ctx context.Context) (int, error) {
	return m.count, m.err
}
