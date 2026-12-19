package tasting

import (
	"slices"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/llm"
)

func TestExtractedEntry(t *testing.T) {
	producer, vintage, score := " Domaine Roulot ", 2020, 120

	extracted := Extracted{
		Producer: &producer,
		Vintage: &vintage,
		Score: &score,
		Bottles: []int{1, 2, 3, 9},
		Notes: Notes{"acidity": "High"},
	}

	// Image 2 is a page of the notes, so it has the id 0.
	entry := extracted.Entry([]int64{11, 0, 13})

	if entry.Wine.Producer != "Domaine Roulot" || entry.Wine.Vintage != 2020 || entry.Wine.VolumeMl != 750 {
		t.Fatalf("unexpected wine, Domaine Roulot 2020 750 ml got %+v", entry.Wine)
	}

	if !slices.Equal(entry.Bottles, []int64{11, 13}) {
		t.Fatalf("unexpected bottles, [11 13] got %v", entry.Bottles)
	}

	if entry.Score != 0 {
		t.Fatalf("unexpected score, a score over 100 is dropped, got %d", entry.Score)
	}

	if entry.Notes["acidity"] != "high" {
		t.Fatalf("unexpected acidity, high got %q", entry.Notes["acidity"])
	}
}

func TestExtractRequest(t *testing.T) {
	request := ExtractRequest("", []Document{{Name: "notes.txt", Text: "Tessons 2020"}}, []Image{
		{Label: "bottle photo", Image: llm.Image{MimeType: "image/png"}},
	})

	for _, expected := range []string{"None.", "1. bottle photo", `<document name="notes.txt">`, "Tessons 2020"} {
		if !strings.Contains(request.Text, expected) {
			t.Fatalf("unexpected text, %q not in %s", expected, request.Text)
		}
	}

	if len(request.Images) != 1 || request.Schema.Name != "tasting" {
		t.Fatalf("unexpected request, 1 image and the tasting schema got %d and %s", len(request.Images), request.Schema.Name)
	}
}
