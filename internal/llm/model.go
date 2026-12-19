package llm

import "encoding/json"

type Request struct {
	Prompt		string
	Schema		Schema
	Text			string
	Images		[]Image
}

type Schema struct {
	Name	string
	Body	json.RawMessage
}

type Image struct {
	MimeType	string
	Data			[]byte
}

// A PDF or an image for OCR.
type Document struct {
	MimeType	string
	Data			[]byte
}

// Model is the model that was asked, for example "mistral-small-latest".
// LLM_MODELS and LLM_PRICES use this name.
// ModelVersion is the model that answered, for example "mistral-small-2506".
// Content is the JSON of a chat response. Text is the Markdown of an OCR response.
type Response struct {
	Model,
	ModelVersion	string
	Content				json.RawMessage
	Text					string
	Usage					Usage
	Duration			int64
}

// An OCR request has pages and no tokens. A chat request has tokens and no pages.
type Usage struct {
	PromptTokens,
	CompletionTokens,
	TotalTokens,
	Pages							int
}
