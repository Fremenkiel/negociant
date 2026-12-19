package contact

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/llm"
)

// The schema must stay in step with the Contact struct,
// or the model returns fields that are lost when decoded.
func TestExtractSchemaMatchesContact(t *testing.T) {
	var schema struct {
		AdditionalProperties	bool										`json:"additionalProperties"`
		Required							[]string								`json:"required"`
		Properties						map[string]json.RawMessage	`json:"properties"`
	}
	if err := json.Unmarshal(extractSchema, &schema); err != nil {
		t.Fatalf("unexpected error, %v", err)
	}

	if schema.AdditionalProperties {
		t.Fatalf("unexpected additionalProperties, false got true")
	}

	var fields []string
	contactType := reflect.TypeOf(Contact{})
	for i := range contactType.NumField() {
		tag := strings.Split(contactType.Field(i).Tag.Get("json"), ",")[0]
		if tag == "" || tag == "-" {
			continue
		}
		fields = append(fields, tag)
	}

	for _, field := range fields {
		if _, ok := schema.Properties[field]; !ok {
			t.Fatalf("unexpected schema, missing property %s", field)
		}
		if !slices.Contains(schema.Required, field) {
			t.Fatalf("unexpected schema, %s is not required", field)
		}
	}

	if len(schema.Properties) != len(fields) {
		t.Fatalf("unexpected property count, %d got %d", len(fields), len(schema.Properties))
	}
}

// Strict structured output returns null for unknown values.
// A null must decode into an empty string, not fail.
func TestExtractOutputDecodes(t *testing.T) {
	output := `{"first_name":"Ada","last_name":null,"company":"Domaine Lovelace","job_title":null,"emails":["ada@domaine.fr"],"phone_numbers":[],"website":null,"address":null,"notes":null}`

	var c Contact
	if err := json.Unmarshal([]byte(output), &c); err != nil {
		t.Fatalf("unexpected error, %v", err)
	}

	if c.FirstName != "Ada" || c.LastName != "" || c.Email() != "ada@domaine.fr" {
		t.Fatalf("unexpected contact, got %+v", c)
	}
}

func TestExtractRequest(t *testing.T) {
	tests := []struct{
		name,
		userContext		string
		documents			[]Document
		expectedText	string
	} {
		{
			name: "no_context",
			userContext: " ",
			expectedText: "<user_context>\nNone.\n</user_context>\n<images>\n1. front of the business card\n</images>\n",
		},
		{
			name: "context_and_document",
			userContext: "Met in Beaune.",
			documents: []Document{{Name: "portfolio \"2025\".pdf", Text: " Grand Cru "}},
			expectedText: "<user_context>\nMet in Beaune.\n</user_context>\n<images>\n1. front of the business card\n</images>\n<document name=\"portfolio '2025'.pdf\">\nGrand Cru\n</document>\n",
		},
	}

	for ti := range tests {
		test := tests[ti]
		t.Run(test.name, func(t *testing.T) {
			images := []Image{{
				Label: "front of the business card",
				Image: llm.Image{MimeType: "image/jpeg", Data: []byte("card")},
			}}
			request := ExtractRequest(test.userContext, test.documents, images)

			if request.Prompt == "" || request.Prompt != extractPrompt {
				t.Fatalf("unexpected prompt, got %q", request.Prompt)
			}
			if request.Schema.Name != "contact" {
				t.Fatalf("unexpected schema name, contact got %s", request.Schema.Name)
			}
			if request.Text != test.expectedText {
				t.Fatalf("unexpected text, %q got %q", test.expectedText, request.Text)
			}
			if len(request.Images) != 1 {
				t.Fatalf("unexpected image count, 1 got %d", len(request.Images))
			}
		})
	}
}
