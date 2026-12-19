package product

import (
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/document"
	"github.com/fremenkiel/negociant/internal/llm"
)

// The version is stored with each mapping result. See contact/prompt.go.
const MapPromptVersion = "product.map.v2"

// The model sees this many rows, never the whole list.
// Code applies the mapping to every row.
const sampleRows = 5

//go:embed prompts/map.v2.md
var mapPrompt string

//go:embed prompts/map.v2.schema.json
var mapSchema []byte

// The structured output of the mapping prompt.
type MapResult struct {
	Supplier		contact.Contact	`json:"supplier"`
	Columns			[]Column				`json:"columns"`
	Currency		*string					`json:"currency"`
	PriceBasis	string					`json:"price_basis"`
	TaxIncluded	bool						`json:"tax_included"`
}

type Column struct {
	Source	string	`json:"source"`
	Field		string	`json:"field"`
}

// A rework of a reviewed result. Current is the result with the corrections of the user,
// and Note says what the model must change.
type Review struct {
	Note		string
	Current	MapResult
}

// Returns the reviewed supplier and mapping in the shape of the model output,
// so the model can start from it. The columns are in the order of the headers.
func NewMapResult(supplier contact.Contact, mapping Mapping, headers []string) MapResult {
	result := MapResult{
		Supplier: supplier,
		PriceBasis: mapping.PriceBasis,
		TaxIncluded: mapping.TaxIncluded,
	}

	if mapping.Currency != "" {
		result.Currency = &mapping.Currency
	}

	for _, header := range headers {
		result.Columns = append(result.Columns, Column{Source: header, Field: mapping.Fields[header]})
	}

	return result
}

// Returns the mapping of the result, cleaned for the columns of the table.
func (m *MapResult) Mapping(headers []string) Mapping {
	mapping := Mapping{
		Fields: map[string]string{},
		PriceBasis: m.PriceBasis,
		TaxIncluded: m.TaxIncluded,
	}

	for _, column := range m.Columns {
		mapping.Fields[column.Source] = column.Field
	}

	if m.Currency != nil {
		mapping.Currency = *m.Currency
	}

	return CleanMapping(headers, mapping)
}

// Builds the stateless request that maps the columns of one price list
// and reads its supplier. The system prompt is fixed. Only the user message changes.
// A rework has a review. It is the same request with the current result and the note added,
// so the model gets no conversation history, only the state to correct.
func MapRequest(userContext string, table *document.Table, review *Review) (llm.Request, error) {
	text, err := mapText(userContext, table, review)
	if err != nil {
		return llm.Request{}, err
	}

	return llm.Request{
		Prompt: mapPrompt,
		Schema: llm.Schema{
			Name: "price_list",
			Body: json.RawMessage(mapSchema),
		},
		Text: text,
	}, nil
}

// Wraps each input in tags, so the model can tell the user context from the price list.
// The review goes last, because it is the newest instruction.
func mapText(userContext string, table *document.Table, review *Review) (string, error) {
	var b strings.Builder

	b.WriteString("<user_context>\n")
	if text := strings.TrimSpace(userContext); text != "" {
		b.WriteString(text)
	} else {
		b.WriteString("None.")
	}
	b.WriteString("\n</user_context>\n")

	b.WriteString("<before_table>\n")
	b.WriteString(table.Before)
	b.WriteString("\n</before_table>\n")

	b.WriteString("<table>\n")
	writeRow(&b, table.Headers)
	b.WriteString("|" + strings.Repeat("---|", len(table.Headers)) + "\n")
	for _, row := range table.Rows[:min(len(table.Rows), sampleRows)] {
		writeRow(&b, row)
	}
	b.WriteString("</table>\n")

	if review == nil {
		return b.String(), nil
	}

	current, err := json.Marshal(review.Current)
	if err != nil {
		return "", err
	}

	b.WriteString("<current_result>\n")
	b.Write(current)
	b.WriteString("\n</current_result>\n")

	b.WriteString("<review_note>\n")
	b.WriteString(strings.TrimSpace(review.Note))
	b.WriteString("\n</review_note>\n")

	return b.String(), nil
}

func writeRow(b *strings.Builder, cells []string) {
	b.WriteString("|")
	for _, cell := range cells {
		b.WriteString(" ")
		b.WriteString(strings.ReplaceAll(cell, "|", "/"))
		b.WriteString(" |")
	}
	b.WriteString("\n")
}
