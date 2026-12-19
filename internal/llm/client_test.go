package llm

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientComplete(t *testing.T) {
	tests := []struct{
		name,
		response,
		expectedContent		string
		status						int
		expectedError			error
	} {
		{
			name: "ok",
			status: http.StatusOK,
			response: `{"model":"mistral-small-2506","choices":[{"message":{"content":"{\"name\":\"Ada\"}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`,
			expectedContent: `{"name":"Ada"}`,
			expectedError: nil,
		},
		{
			name: "truncated",
			status: http.StatusOK,
			response: `{"choices":[{"message":{"content":"{\"na"},"finish_reason":"length"}]}`,
			expectedError: ErrTruncated,
		},
		{
			name: "empty",
			status: http.StatusOK,
			response: `{"choices":[]}`,
			expectedError: ErrEmptyResponse,
		},
		{
			name: "unauthorized",
			status: http.StatusUnauthorized,
			response: `{"message":"Unauthorized"}`,
			expectedError: ErrRequestFailed,
		},
	}

	for ti := range tests {
		test := tests[ti]

		t.Run(test.name, func(t *testing.T) {
			var received chatRequest
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/chat/completions" {
					t.Fatalf("unexpected path, /chat/completions got %s", r.URL.Path)
				}

				if r.Header.Get("Authorization") != "Bearer key" {
					t.Fatalf("unexpected authorization header, got %s", r.Header.Get("Authorization"))
				}
				json.NewDecoder(r.Body).Decode(&received)

				w.WriteHeader(test.status)
				w.Write([]byte(test.response))
			}))
			defer server.Close()

			client := NewClient(server.URL, "key")
			response, err := client.Complete(
				t.Context(),
				"mistral-small-latest",
				Request{
					Prompt: "Extract the contact.",
					Schema: Schema{Name: "contact", Body: json.RawMessage(`{"type":"object"}`)},
					Text: "Met in Beaune.",
					Images: []Image{{MimeType: "image/jpeg", Data: []byte("card")}},
				},
				)

			if !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected error, %v got %v", test.expectedError, err)
			}

			if received.Model != "mistral-small-latest" {
				t.Fatalf("unexpected model, mistral-small-latest got %s", received.Model)
			}

			if received.ResponseFormat.JsonSchema.Name != "contact" {
				t.Fatalf("unexpected schema name, contact got %s", received.ResponseFormat.JsonSchema.Name)
			}

			if received.RandomSeed != seed {
				t.Fatalf("unexpected random seed, %d got %d", seed, received.RandomSeed)
			}

			if err == nil && (response.Model != "mistral-small-latest" || response.ModelVersion != "mistral-small-2506") {
				t.Fatalf("unexpected model, mistral-small-latest and mistral-small-2506 got %s and %s", response.Model, response.ModelVersion)
			}

			if err == nil && string(response.Content) != test.expectedContent {
				t.Fatalf("unexpected content, %s got %s", test.expectedContent, response.Content)
			}
		})
	}
}

func TestClientOCR(t *testing.T) {
	tests := []struct{
		name,
		mimeType,
		response,
		expectedType,
		expectedText		string
		status					int
		expectedPages		int
		expectedError		error
	} {
		{
			name: "pdf",
			mimeType: "application/pdf",
			status: http.StatusOK,
			response: `{"model":"mistral-ocr-2505","pages":[{"index":0,"markdown":"# Domaine Lovelace\n"},{"index":1,"markdown":"| Cuvée | Prix |"}],"usage_info":{"pages_processed":2}}`,
			expectedType: "document_url",
			expectedText: "# Domaine Lovelace\n\n| Cuvée | Prix |",
			expectedPages: 2,
			expectedError: nil,
		},
		{
			name: "image",
			mimeType: "image/png",
			status: http.StatusOK,
			response: `{"model":"mistral-ocr-2505","pages":[{"index":0,"markdown":"Ada Lovelace"}],"usage_info":{"pages_processed":1}}`,
			expectedType: "image_url",
			expectedText: "Ada Lovelace",
			expectedPages: 1,
			expectedError: nil,
		},
		{
			name: "no_pages",
			mimeType: "application/pdf",
			status: http.StatusOK,
			response: `{"model":"mistral-ocr-2505","pages":[],"usage_info":{"pages_processed":0}}`,
			expectedType: "document_url",
			expectedError: ErrEmptyResponse,
		},
		{
			name: "too_large",
			mimeType: "application/pdf",
			status: http.StatusRequestEntityTooLarge,
			response: `{"message":"Document too large"}`,
			expectedType: "document_url",
			expectedError: ErrRequestFailed,
		},
	}

	for ti := range tests {
		test := tests[ti]

		t.Run(test.name, func(t *testing.T) {
			var received ocrRequest
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/ocr" {
					t.Fatalf("unexpected path, /ocr got %s", r.URL.Path)
				}

				if r.Header.Get("Authorization") != "Bearer key" {
					t.Fatalf("unexpected authorization header, got %s", r.Header.Get("Authorization"))
				}
				json.NewDecoder(r.Body).Decode(&received)

				w.WriteHeader(test.status)
				w.Write([]byte(test.response))
			}))
			defer server.Close()

			client := NewClient(server.URL, "key")
			response, err := client.OCR(t.Context(), Document{MimeType: test.mimeType, Data: []byte("file")})

			if !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected error, %v got %v", test.expectedError, err)
			}

			if received.Model != OcrModel {
				t.Fatalf("unexpected model, %s got %s", OcrModel, received.Model)
			}

			if received.Document.Type != test.expectedType {
				t.Fatalf("unexpected document type, %s got %s", test.expectedType, received.Document.Type)
			}

			expectedUrl := "data:" + test.mimeType + ";base64,ZmlsZQ=="
			if received.Document.DocumentUrl + received.Document.ImageUrl != expectedUrl {
				t.Fatalf("unexpected document url, %s got %s", expectedUrl, received.Document.DocumentUrl + received.Document.ImageUrl)
			}

			if err != nil {
				return
			}

			if response.Text != test.expectedText {
				t.Fatalf("unexpected text, %q got %q", test.expectedText, response.Text)
			}

			if response.Usage.Pages != test.expectedPages || response.Model != OcrModel {
				t.Fatalf("unexpected usage, %d pages of %s got %d pages of %s", test.expectedPages, OcrModel, response.Usage.Pages, response.Model)
			}
		})
	}
}
