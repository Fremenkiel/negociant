package product

import (
	"slices"
	"testing"
)

func TestKeys(t *testing.T) {
	tests := []struct{
		name							string
		a,
		b									Row
		expectedSame			bool
	} {
		{
			name: "accents_and_filler_words",
			a: Row{Producer: "Domaine Leflaive", Name: "Puligny-Montrachet", Vintage: 2019, VolumeMl: 750},
			b: Row{Producer: "LEFLAIVE", Name: "Puligny Montrachet", Vintage: 2019, VolumeMl: 750},
			expectedSame: true,
		},
		{
			name: "word_order",
			a: Row{Producer: "Château Margaux", Name: "Grand Vin", Vintage: 2015, VolumeMl: 750},
			b: Row{Producer: "Ch. Margaux", Name: "Vin Grand", Vintage: 2015, VolumeMl: 750},
			expectedSame: true,
		},
		{
			name: "other_vintage",
			a: Row{Producer: "Leflaive", Name: "Puligny-Montrachet", Vintage: 2019, VolumeMl: 750},
			b: Row{Producer: "Leflaive", Name: "Puligny-Montrachet", Vintage: 2020, VolumeMl: 750},
			expectedSame: false,
		},
		{
			name: "other_volume",
			a: Row{Producer: "Leflaive", Name: "Puligny-Montrachet", Vintage: 2019, VolumeMl: 750},
			b: Row{Producer: "Leflaive", Name: "Puligny-Montrachet", Vintage: 2019, VolumeMl: 1500},
			expectedSame: false,
		},
		{
			name: "same_lwin_other_spelling",
			a: Row{Lwin: "10123612019", Producer: "Roulot", Name: "Meursault", Vintage: 2019, VolumeMl: 750},
			b: Row{Lwin: "1012361", Producer: "Dom. J.-M. Roulot", Name: "Meursault AC", Vintage: 2019, VolumeMl: 750},
			expectedSame: true,
		},
		{
			name: "same_gtin_other_vintage",
			a: Row{Gtin: "3760123450012", Name: "Brut Réserve", Vintage: 2018, VolumeMl: 750},
			b: Row{Gtin: "3760123450012", Name: "Brut Réserve", Vintage: 2019, VolumeMl: 750},
			expectedSame: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a := Keys("people/a", test.a)
			b := Keys("people/b", test.b)

			same := slices.ContainsFunc(a, func(key string) bool { return slices.Contains(b, key) })
			if same != test.expectedSame {
				t.Fatalf("unexpected match, %v got %v\n%v\n%v", test.expectedSame, same, a, b)
			}
		})
	}
}

func TestSimilarity(t *testing.T) {
	tests := []struct{
		name							string
		a,
		b									Wine
		expectedSuggest		bool
	} {
		{
			name: "typo",
			a: Wine{Producer: "Domaine Roulot", Name: "Meursault Tessons"},
			b: Wine{Producer: "Roulot", Name: "Meursault Tesson"},
			expectedSuggest: true,
		},
		{
			name: "extra_word",
			a: Wine{Producer: "Leflaive", Name: "Puligny-Montrachet 1er Cru Les Pucelles"},
			b: Wine{Producer: "Leflaive", Name: "Puligny-Montrachet Pucelles"},
			expectedSuggest: true,
		},
		{
			name: "longer_producer",
			a: Wine{Producer: "Domaine Jean-Marc Roulot", Name: "Meursault"},
			b: Wine{Producer: "Roulot", Name: "Meursault AOC"},
			expectedSuggest: true,
		},
		{
			name: "village_and_vineyard",
			a: Wine{Producer: "Roulot", Name: "Meursault"},
			b: Wine{Producer: "Roulot", Name: "Meursault Tessons"},
			expectedSuggest: false,
		},
		{
			name: "other_vineyard",
			a: Wine{Producer: "Leflaive", Name: "Puligny-Montrachet Les Pucelles"},
			b: Wine{Producer: "Leflaive", Name: "Puligny-Montrachet Les Folatières"},
			expectedSuggest: false,
		},
		{
			name: "other_premier_cru",
			a: Wine{Producer: "Leflaive", Name: "Puligny-Montrachet 1er Cru Les Pucelles"},
			b: Wine{Producer: "Leflaive", Name: "Puligny-Montrachet 1er Cru Clavoillon"},
			expectedSuggest: false,
		},
		{
			name: "other_producer",
			a: Wine{Producer: "Roulot", Name: "Meursault"},
			b: Wine{Producer: "Coche-Dury", Name: "Meursault"},
			expectedSuggest: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			score := Similarity(test.a, test.b)

			if (score >= suggestScore) != test.expectedSuggest {
				t.Fatalf("unexpected suggestion, %v got score %d", test.expectedSuggest, score)
			}
		})
	}
}
