package settings

import (
	"errors"
	"testing"

	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/testutil"
)

var models = []string{"mistral-small-latest", "mistral-medium-latest"}

func TestServiceSetModel(t *testing.T) {
	tests := []struct{
		name,
		model,
		expectedModel		string
		expectedError		error
	} {
		{
			name: "valid_model",
			model: "mistral-medium-latest",
			expectedModel: "mistral-medium-latest",
			expectedError: nil,
		},
		{
			name: "invalid_model",
			model: "gpt-5",
			expectedModel: "mistral-small-latest",
			expectedError: ErrInvalidModel,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := New(testutil.NewDatabase(t))
			service := NewService(repo, llm.NewService(nil, models))

			if err := service.SetModel(t.Context(), test.model); !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected error, %v got %v", test.expectedError, err)
			}

			if model := service.Get().Model; model != test.expectedModel {
				t.Fatalf("unexpected model, %s got %s", test.expectedModel, model)
			}
		})
	}
}

// A saved model must survive a restart. A new llm service is a restart.
func TestServiceLoad(t *testing.T) {
	tests := []struct{
		name,
		saved,
		expectedModel		string
	} {
		{
			name: "no_saved_model",
			saved: "",
			expectedModel: "mistral-small-latest",
		},
		{
			name: "saved_model",
			saved: "mistral-medium-latest",
			expectedModel: "mistral-medium-latest",
		},
		{
			name: "saved_model_removed_from_list",
			saved: "mistral-large-latest",
			expectedModel: "mistral-small-latest",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := New(testutil.NewDatabase(t))

			if test.saved != "" {
				if err := repo.SetSetting(t.Context(), SetSettingParams{Key: KeyModel, Value: test.saved}); err != nil {
					t.Fatal(err)
				}
			}

			service := NewService(repo, llm.NewService(nil, models))

			if err := service.Load(t.Context()); err != nil {
				t.Fatalf("unexpected error, %v", err)
			}

			if model := service.Get().Model; model != test.expectedModel {
				t.Fatalf("unexpected model, %s got %s", test.expectedModel, model)
			}
		})
	}
}
