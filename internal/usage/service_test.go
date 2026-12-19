package usage

import (
	"errors"
	"testing"

	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/testutil"
)

func TestParsePrices(t *testing.T) {
	tests := []struct{
		name							string
		list							string
		expectedResponse	map[string]Price
		expectedError			error
	} {
		{
			name: "prices",
			list: "mistral-small-latest=0.1/0.3, mistral-medium-latest=0.4/2",
			expectedResponse: map[string]Price{
				"mistral-small-latest": {Input: 0.1, Output: 0.3},
				"mistral-medium-latest": {Input: 0.4, Output: 2},
			},
			expectedError: nil,
		},
		{
			name: "empty",
			list: "",
			expectedResponse: map[string]Price{},
			expectedError: nil,
		},
		{
			name: "no_output_price",
			list: "mistral-small-latest=0.1",
			expectedResponse: nil,
			expectedError: ErrInvalidPrice,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, err := ParsePrices(test.list)
			if !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if len(test.expectedResponse) != len(response) {
				t.Fatalf("unexpected response len, %d got %d", len(test.expectedResponse), len(response))
			}

			for model, price := range test.expectedResponse {
				if response[model] != price {
					t.Fatalf("unexpected price for %s, %v got %v", model, price, response[model])
				}
			}
		})
	}
}

func TestParseOcrPrice(t *testing.T) {
	tests := []struct{
		name							string
		value							string
		expectedResponse	float64
		expectedError			error
	} {
		{
			name: "price",
			value: " 1.5 ",
			expectedResponse: 1.5,
			expectedError: nil,
		},
		{
			name: "empty",
			value: "",
			expectedResponse: 0,
			expectedError: nil,
		},
		{
			name: "not_a_number",
			value: "one dollar",
			expectedResponse: 0,
			expectedError: ErrInvalidOcrPrice,
		},
		{
			name: "negative",
			value: "-1",
			expectedResponse: 0,
			expectedError: ErrInvalidOcrPrice,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response, err := ParseOcrPrice(test.value)
			if !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if response != test.expectedResponse {
				t.Fatalf("unexpected price, %v got %v", test.expectedResponse, response)
			}
		})
	}
}

func TestServiceCost(t *testing.T) {
	tests := []struct{
		name					string
		model					string
		usage					llm.Usage
		ocrPrice			float64
		expectedCost	int64
	} {
		{
			name: "known_model",
			model: "mistral-small-latest",
			usage: llm.Usage{PromptTokens: 2000, CompletionTokens: 200},
			expectedCost: 260,
		},
		{
			name: "unknown_model",
			model: "gpt-5",
			usage: llm.Usage{PromptTokens: 2000, CompletionTokens: 200},
			expectedCost: 0,
		},
		{
			name: "ocr",
			model: llm.OcrModel,
			usage: llm.Usage{Pages: 3},
			ocrPrice: 1,
			expectedCost: 3000,
		},
		{
			name: "ocr_without_price",
			model: llm.OcrModel,
			usage: llm.Usage{Pages: 3},
			ocrPrice: 0,
			expectedCost: 0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(nil, nil, map[string]Price{
				"mistral-small-latest": {Input: 0.1, Output: 0.3},
			}, test.ocrPrice)

			if cost := service.Cost(test.model, test.usage); cost != test.expectedCost {
				t.Fatalf("unexpected cost, %d got %d", test.expectedCost, cost)
			}
		})
	}
}

func TestServiceLogAndToday(t *testing.T) {
	service := NewService(
		New(testutil.NewDatabase(t)),
		&mockLlm{},
		map[string]Price{"mistral-small-latest": {Input: 0.1, Output: 0.3}},
		1,
		)

	response := &llm.Response{
		Model: "mistral-small-latest",
		Usage: llm.Usage{PromptTokens: 2000, CompletionTokens: 200, TotalTokens: 2200},
		Duration: 1200,
	}

	for range 2 {
		if err := service.Log(t.Context(), "job-1", "contact.extract.v1", response); err != nil {
			t.Fatalf("unexpected err, %v", err)
		}
	}

	// The OCR request is the newest, but the review page shows the extraction.
	ocr := &llm.Response{Model: llm.OcrModel, Usage: llm.Usage{Pages: 2}}
	if err := service.Log(t.Context(), "job-1", "ocr", ocr); err != nil {
		t.Fatalf("unexpected err, %v", err)
	}

	summary, err := service.Today(t.Context())
	if err != nil {
		t.Fatalf("unexpected err, %v", err)
	}

	expected := Summary{Model: "mistral-small-latest", Requests: 3, Tokens: 4400, CostMicros: 2520}
	if *summary != expected {
		t.Fatalf("unexpected summary, %v got %v", expected, *summary)
	}

	usage, err := service.GetByJob(t.Context(), "job-1")
	if err != nil || usage == nil || usage.PromptTokens != 2000 || usage.PromptVersion != "contact.extract.v1" {
		t.Fatalf("unexpected usage, %v (%v)", usage, err)
	}

	if usage, _ := service.GetByJob(t.Context(), "job-2"); usage != nil {
		t.Fatalf("unexpected usage, nil got %v", usage)
	}
}

type mockLlm struct {}

func (m *mockLlm) Model() string { return "mistral-small-latest" }
