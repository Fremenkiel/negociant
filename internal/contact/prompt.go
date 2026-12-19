package contact

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/fremenkiel/negociant/internal/llm"
)

// The version is stored with each extraction result,
// so a result can be traced back to the prompt and schema that made it.
// Add a new file pair and change the version when the prompt changes.
// The old pairs stay in prompts/, because the old results name them.
const ExtractPromptVersion = "contact.extract.v2"

//go:embed prompts/extract.v2.md
var extractPrompt string

//go:embed prompts/extract.v2.schema.json
var extractSchema []byte

// A document attached to a capture, after its text is extracted.
type Document struct {
	Name,
	Text	string
}

// An image of a capture. The label tells the model what the image shows,
// for example "front of the business card".
type Image struct {
	Label	string
	llm.Image
}

// Builds the stateless request that extracts one contact
// from business card images, user context and attached documents.
// The system prompt is fixed. Only the user message changes.
func ExtractRequest(userContext string, documents []Document, images []Image) llm.Request {
	request := llm.Request{
		Prompt: extractPrompt,
		Schema: llm.Schema{
			Name: "contact",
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

// Wraps each input in tags, so the model can tell
// the user context from the source documents.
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
