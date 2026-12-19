package llm

import (
	"context"
	"errors"
	"testing"
)

type mockClient struct {
	model string
}

func (m *mockClient) Complete(ctx context.Context, model string, request Request) (*Response, error) {
	m.model = model
	return &Response{Model: model}, nil
}

func (m *mockClient) OCR(ctx context.Context, document Document) (*Response, error) {
	return &Response{Model: OcrModel, Usage: Usage{Pages: 1}}, nil
}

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

	for ti := range tests {
		test := tests[ti]

		t.Run(test.name, func(t *testing.T) {
			client := &mockClient{}
			service := NewService(
				client,
				[]string{"mistral-small-latest", "mistral-medium-latest"},
				)

			if err := service.SetModel(test.model); !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected error, %v got %v", test.expectedError, err)
			}

			if _, err := service.Extract(t.Context(), Request{}); err != nil {
				t.Fatalf("unexpected error, %v", err)
			}

			if client.model != test.expectedModel {
				t.Fatalf("unexpected model, %s got %s", test.expectedModel, client.model)
			}
		})
	}
}
