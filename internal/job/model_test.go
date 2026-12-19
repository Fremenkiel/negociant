package job

import (
	"testing"
	"time"
)

func TestTitle(t *testing.T) {
	tests := []struct{
		name			string
		result		string
		expected	string
	} {
		{
			name: "not_parsed",
			result: "",
			expected: "PXL_20261218_135155822.jpg",
		},
		{
			name: "rep",
			result: `{"supplier":{"first_name":"Ada","last_name":"Lovelace"}}`,
			expected: "Ada Lovelace",
		},
		{
			name: "company",
			result: `{"supplier":{"first_name":"Ada","company":"Domaine Leflaive"}}`,
			expected: "Domaine Leflaive",
		},
		{
			name: "one_wine",
			result: `{"entries":[{"wine":{"producer":"Roulot","name":"Tessons","vintage":2020}}]}`,
			expected: "Roulot Tessons 2020",
		},
		{
			name: "wines",
			result: `{"entries":[{"heading":"Tessons"},{"heading":"Le Bourg"}]}`,
			expected: "2 wines tasted",
		},
		{
			name: "empty_visit",
			result: `{}`,
			expected: "PXL_20261218_135155822.jpg",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			j := Job{FileName: "PXL_20261218_135155822.jpg", Result: test.result}

			if title := j.Title(); title != test.expected {
				t.Errorf("expected %q, got %q", test.expected, title)
			}
		})
	}
}

func TestFormatTime(t *testing.T) {
	now := time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC)

	tests := []struct{
		name,
		expected	string
		time			time.Time
	} {
		{name: "today", time: time.Date(2026, 12, 18, 9, 5, 0, 0, time.UTC), expected: "09:05"},
		{name: "this_year", time: time.Date(2026, 3, 2, 9, 5, 0, 0, time.UTC), expected: "2 Mar, 09:05"},
		{name: "last_year", time: time.Date(2025, 12, 18, 9, 5, 0, 0, time.UTC), expected: "18 Dec 2025"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := FormatTime(test.time, now); got != test.expected {
				t.Fatalf("unexpected time, %s got %s", test.expected, got)
			}
		})
	}
}
