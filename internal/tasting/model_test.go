package tasting

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestNotesClean(t *testing.T) {
	tests := []struct{
		name			string
		notes,
		expected	Notes
	} {
		{
			name: "scale_value_any_case",
			notes: Notes{"acidity": "Medium(+)", "finish": " long "},
			expected: Notes{"acidity": "medium(+)", "finish": "long"},
		},
		{
			name: "value_not_on_scale",
			notes: Notes{"acidity": "very high", "body": "full"},
			expected: Notes{"body": "full"},
		},
		{
			name: "free_text_kept_as_written",
			notes: Notes{"aromas": "Lemon, Flint"},
			expected: Notes{"aromas": "Lemon, Flint"},
		},
		{
			name: "unknown_field",
			notes: Notes{"price": "40"},
			expected: Notes{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.notes.Clean()

			if len(got) != len(test.expected) {
				t.Fatalf("unexpected notes, %v got %v", test.expected, got)
			}

			for key, value := range test.expected {
				if got[key] != value {
					t.Fatalf("unexpected %s, %q got %q", key, value, got[key])
				}
			}
		})
	}
}

func TestParseScore(t *testing.T) {
	tests := []struct{
		value						string
		expectedScore		int
		expectedError		bool
	} {
		{value: "", expectedScore: 0},
		{value: "93", expectedScore: 93},
		{value: " 100 ", expectedScore: 100},
		{value: "101", expectedError: true},
		{value: "17/20", expectedError: true},
	}

	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			score, message := ParseScore(test.value)

			if score != test.expectedScore || (message != "") != test.expectedError {
				t.Fatalf("unexpected result, %d (error %v) got %d (%q)", test.expectedScore, test.expectedError, score, message)
			}
		})
	}
}

// The schema and Fields must name the same fields with the same scales,
// or the model returns values that Clean drops.
func TestSchemaMatchesFields(t *testing.T) {
	var schema struct {
		Properties struct {
			Tastings struct {
				Items struct {
					Properties struct {
						Notes struct {
							Required		[]string
							Properties	map[string]struct {
								Enum	[]*string
							}
						}
					}
				}
			}
		}
	}

	if err := json.Unmarshal(extractSchema, &schema); err != nil {
		t.Fatal(err)
	}

	notes := schema.Properties.Tastings.Items.Properties.Notes

	if len(notes.Required) != len(Fields) {
		t.Fatalf("unexpected field count, %d got %d", len(Fields), len(notes.Required))
	}

	for _, field := range Fields {
		property, ok := notes.Properties[field.Key]
		if !ok || !slices.Contains(notes.Required, field.Key) {
			t.Fatalf("missing field %s in the schema", field.Key)
		}

		var options []string
		for _, value := range property.Enum {
			if value != nil {
				options = append(options, *value)
			}
		}

		if !slices.Equal(options, field.Options) {
			t.Fatalf("unexpected options of %s, %v got %v", field.Key, field.Options, options)
		}
	}
}
