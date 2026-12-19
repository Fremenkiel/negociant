package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// The base of the Mistral API. The client adds the path of each endpoint.
const MistralUrl = "https://api.mistral.ai/v1"

// The OCR model. It reads a PDF or an image and returns each page as Markdown.
const OcrModel = "mistral-ocr-latest"

// A fixed seed and a temperature of 0 make the model give the same answer to the same input,
// so two extractions with the same source hash can be compared.
const seed = 42

type Client struct {
	http		*http.Client
	url,
	apiKey	string
}

var _ client = (*Client)(nil)

func NewClient(url, apiKey string) *Client {
	return &Client{
		http: &http.Client{},
		url: url,
		apiKey: apiKey,
	}
}

func (c *Client) Complete(ctx context.Context, model string, request Request) (*Response, error) {
	var chat chatResponse
	if err := c.post(ctx, "/chat/completions", newChatRequest(model, request), &chat); err != nil {
		return nil, err
	}

	if len(chat.Choices) == 0 || len(chat.Choices[0].Message.Content) == 0 {
		return nil, ErrEmptyResponse
	}

	choice := chat.Choices[0]
	if choice.FinishReason == "length" {
		return nil, ErrTruncated
	}

	return &Response{
		Model: model,
		ModelVersion: chat.Model,
		Content: json.RawMessage(choice.Message.Content),
		Usage: Usage{
			PromptTokens: chat.Usage.PromptTokens,
			CompletionTokens: chat.Usage.CompletionTokens,
			TotalTokens: chat.Usage.TotalTokens,
		},
	}, nil
}

// Reads a PDF or an image with Mistral OCR.
// The pages come back as Markdown, with the tables as Markdown tables.
// Mistral prices OCR per page, so the usage has the pages and no tokens.
func (c *Client) OCR(ctx context.Context, document Document) (*Response, error) {
	var ocr ocrResponse
	if err := c.post(ctx, "/ocr", newOcrRequest(document), &ocr); err != nil {
		return nil, err
	}

	if len(ocr.Pages) == 0 {
		return nil, ErrEmptyResponse
	}

	pages := make([]string, len(ocr.Pages))
	for i := range ocr.Pages {
		pages[i] = strings.TrimSpace(ocr.Pages[i].Markdown)
	}

	return &Response{
		Model: OcrModel,
		ModelVersion: ocr.Model,
		Text: strings.Join(pages, "\n\n"),
		Usage: Usage{
			Pages: ocr.UsageInfo.PagesProcessed,
		},
	}, nil
}

// Sends one JSON request to the Mistral API and decodes the JSON response into out.
func (c *Client) post(ctx context.Context, path string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url + path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer " + c.apiKey)

	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
		return fmt.Errorf("%w: %s %s", ErrRequestFailed, res.Status, message)
	}

	return json.NewDecoder(res.Body).Decode(out)
}

// Builds the Mistral chat request.
// The prompt is the system message. The text and images are the user message.
func newChatRequest(model string, request Request) chatRequest {
	parts := []part{{Type: "text", Text: request.Text}}
	for _, image := range request.Images {
		parts = append(parts, part{
			Type: "image_url",
			ImageUrl: fmt.Sprintf(
				"data:%s;base64,%s",
				image.MimeType,
				base64.StdEncoding.EncodeToString(image.Data),
				),
		})
	}

	return chatRequest{
		Model: model,
		Temperature: 0,
		RandomSeed: seed,
		Messages: []message{
			{Role: "system", Content: request.Prompt},
			{Role: "user", Content: parts},
		},
		ResponseFormat: responseFormat{
			Type: "json_schema",
			JsonSchema: jsonSchema{
				Name: request.Schema.Name,
				Schema: request.Schema.Body,
				Strict: true,
			},
		},
	}
}

// Builds the Mistral OCR request. A PDF is sent as a document and an image as an image,
// both as a base64 data URL, so the file is not uploaded first.
func newOcrRequest(document Document) ocrRequest {
	url := fmt.Sprintf(
		"data:%s;base64,%s",
		document.MimeType,
		base64.StdEncoding.EncodeToString(document.Data),
		)

	source := ocrDocument{Type: "document_url", DocumentUrl: url}
	if strings.HasPrefix(document.MimeType, "image/") {
		source = ocrDocument{Type: "image_url", ImageUrl: url}
	}

	return ocrRequest{
		Model: OcrModel,
		Document: source,
	}
}

type chatRequest struct {
	Model						string					`json:"model"`
	Temperature			float64					`json:"temperature"`
	RandomSeed			int							`json:"random_seed"`
	Messages				[]message				`json:"messages"`
	ResponseFormat	responseFormat	`json:"response_format"`
}

type message struct {
	Role		string	`json:"role"`
	Content	any			`json:"content"`
}

type part struct {
	Type			string	`json:"type"`
	Text			string	`json:"text,omitempty"`
	ImageUrl	string	`json:"image_url,omitempty"`
}

type responseFormat struct {
	Type				string			`json:"type"`
	JsonSchema	jsonSchema	`json:"json_schema"`
}

type jsonSchema struct {
	Name		string					`json:"name"`
	Schema	json.RawMessage	`json:"schema"`
	Strict	bool						`json:"strict"`
}

type chatResponse struct {
	Model		string	`json:"model"`
	Choices	[]struct {
		Message	struct {
			Content	string	`json:"content"`
		}											`json:"message"`
		FinishReason	string	`json:"finish_reason"`
	}												`json:"choices"`
	Usage		struct {
		PromptTokens			int	`json:"prompt_tokens"`
		CompletionTokens	int	`json:"completion_tokens"`
		TotalTokens				int	`json:"total_tokens"`
	}												`json:"usage"`
}

type ocrRequest struct {
	Model			string			`json:"model"`
	Document	ocrDocument	`json:"document"`
}

type ocrDocument struct {
	Type				string	`json:"type"`
	DocumentUrl	string	`json:"document_url,omitempty"`
	ImageUrl		string	`json:"image_url,omitempty"`
}

type ocrResponse struct {
	Model			string	`json:"model"`
	Pages			[]struct {
		Markdown	string	`json:"markdown"`
	}									`json:"pages"`
	UsageInfo	struct {
		PagesProcessed	int	`json:"pages_processed"`
	}									`json:"usage_info"`
}
