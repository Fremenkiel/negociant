package tasting

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/fremenkiel/negociant/internal/llm"
)

// The version is stored with each extraction result. See contact/prompt.go.
const ExtractPromptVersion = "tasting.extract.v1"

//go:embed prompts/extract.v1.md
var extractPrompt string

//go:embed prompts/extract.v1.schema.json
var extractSchema []byte

// A tasting note as text, typed or read from a PDF with OCR.
type Document struct {
	Name,
	Text	string
}

// An image of a tasting. The label tells the model what the image shows,
// for example "bottle photo".
type Image struct {
	Label	string
	llm.Image
}

// The structured output of the extraction prompt.
type ExtractResult struct {
	Tastings	[]Extracted	`json:"tastings"`
}

// One tasted wine as the model reads it. Bottles are image numbers, starting at 1.
type Extracted struct {
	Heading		*string		`json:"heading"`
	Bottles		[]int			`json:"bottles"`
	Producer	*string		`json:"producer"`
	Name			*string		`json:"name"`
	Vintage		*int			`json:"vintage"`
	VolumeMl	*int			`json:"volume_ml"`
	Notes			Notes			`json:"notes"`
	Thoughts	*string		`json:"thoughts"`
	Score			*int			`json:"score"`
}

// Builds the stateless request that reads the bottles and the notes of one tasting.
// The system prompt is fixed. Only the user message changes.
func ExtractRequest(userContext string, documents []Document, images []Image) llm.Request {
	request := llm.Request{
		Prompt: extractPrompt,
		Schema: llm.Schema{
			Name: "tasting",
			Body: json.RawMessage(extractSchema),
		},
		Text: extractText(userContext, documents, images),
		Images: make([]llm.Image, len(images)),
	}

	for i := range images {
		request.Images[i] = images[i].Image
	}

	return request
}

// Wraps each input in tags, so the model can tell the user context from the notes.
// The images list gives the label of each image, in the order the images are sent.
func extractText(userContext string, documents []Document, images []Image) string {
	var b strings.Builder

	b.WriteString("<user_context>\n")
	if text := strings.TrimSpace(userContext); text != "" {
		b.WriteString(text)
	} else {
		b.WriteString("None.")
	}
	b.WriteString("\n</user_context>\n")

	b.WriteString("<images>\n")
	for i, image := range images {
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(". ")
		b.WriteString(image.Label)
		b.WriteString("\n")
	}
	b.WriteString("</images>\n")

	for _, document := range documents {
		b.WriteString("<document name=\"")
		b.WriteString(strings.ReplaceAll(document.Name, "\"", "'"))
		b.WriteString("\">\n")
		b.WriteString(strings.TrimSpace(document.Text))
		b.WriteString("\n</document>\n")
	}

	return b.String()
}

// Returns the entry of one extracted wine, cleaned for the review page.
// fileIDs are the ids of the job files, in the order the images were sent,
// so an image number becomes the id of its file. A note page has the id 0, because it is no bottle.
// A number out of range or of a note page is dropped.
// A bottle without a volume on the label is a bottle of 750 ml.
func (e *Extracted) Entry(fileIDs []int64) Entry {
	entry := Entry{
		Heading: deref(e.Heading),
		Wine: Wine{
			Producer: strings.TrimSpace(deref(e.Producer)),
			Name: strings.TrimSpace(deref(e.Name)),
			VolumeMl: 750,
		},
		Notes: e.Notes.Clean(),
		Thoughts: strings.TrimSpace(deref(e.Thoughts)),
	}

	if e.Vintage != nil && *e.Vintage > 1800 {
		entry.Wine.Vintage = *e.Vintage
	}

	if e.VolumeMl != nil && *e.VolumeMl > 0 {
		entry.Wine.VolumeMl = *e.VolumeMl
	}

	if e.Score != nil && *e.Score > 0 && *e.Score <= MaxScore {
		entry.Score = *e.Score
	}

	for _, number := range e.Bottles {
		if number >= 1 && number <= len(fileIDs) && fileIDs[number - 1] != 0 {
			entry.Bottles = append(entry.Bottles, fileIDs[number - 1])
		}
	}

	return entry
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}

	return *p
}
