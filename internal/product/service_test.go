package product

import (
	"testing"

	"github.com/fremenkiel/negociant/internal/testutil"
)

var (
	puligny = Row{Producer: "Domaine Leflaive", Name: "Puligny-Montrachet", Vintage: 2019, VolumeMl: 750, PriceMicros: 80_000_000}
	tessons = Row{Producer: "Domaine Roulot", Name: "Meursault Tessons", Vintage: 2020, VolumeMl: 750, PriceMicros: 95_000_000}
)

func TestServiceImport(t *testing.T) {
	tests := []struct{
		name							string
		first,
		second						Import
		expectedWines			int
		expectedOffers		int
		expectedSummary		Summary
		expectedMerges		int
	} {
		{
			name: "same_wine_two_suppliers",
			first: Import{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{puligny}},
			second: Import{SupplierID: "people/b", SupplierName: "B", Currency: "EUR", Rows: []Row{
				{Producer: "LEFLAIVE", Name: "Puligny Montrachet", Vintage: 2019, VolumeMl: 750, PriceMicros: 78_000_000},
			}},
			expectedWines: 1,
			expectedOffers: 2,
			expectedSummary: Summary{Rows: 1, New: 1},
		},
		{
			name: "price_change_same_supplier",
			first: Import{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{puligny}},
			second: Import{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{
				{Producer: "Leflaive", Name: "Puligny-Montrachet", Vintage: 2019, VolumeMl: 750, PriceMicros: 82_000_000},
			}},
			expectedWines: 1,
			expectedOffers: 1,
			expectedSummary: Summary{Rows: 1, Changed: 1},
		},
		{
			name: "probable_duplicate",
			first: Import{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{tessons}},
			second: Import{SupplierID: "people/b", SupplierName: "B", Currency: "EUR", Rows: []Row{
				{Producer: "Roulot", Name: "Meursault Tesson", Vintage: 2020, VolumeMl: 750, PriceMicros: 90_000_000},
			}},
			expectedWines: 2,
			expectedOffers: 2,
			expectedSummary: Summary{Rows: 1, Probable: 1},
			expectedMerges: 1,
		},
		{
			name: "other_vintage",
			first: Import{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{tessons}},
			second: Import{SupplierID: "people/b", SupplierName: "B", Currency: "EUR", Rows: []Row{
				{Producer: "Roulot", Name: "Meursault Tessons", Vintage: 2021, VolumeMl: 750, PriceMicros: 90_000_000},
			}},
			expectedWines: 2,
			expectedOffers: 2,
			expectedSummary: Summary{Rows: 1, New: 1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(NewRepository(testutil.NewDatabase(t)))

			if _, err := service.Import(t.Context(), test.first); err != nil {
				t.Fatal(err)
			}

			summary, err := service.Import(t.Context(), test.second)
			if err != nil {
				t.Fatalf("unexpected err, %v", err)
			}

			if summary != test.expectedSummary {
				t.Fatalf("unexpected summary, %+v got %+v", test.expectedSummary, summary)
			}

			wines, err := service.Count(t.Context())
			if err != nil || wines != test.expectedWines {
				t.Fatalf("unexpected wines, %d got %d (%v)", test.expectedWines, wines, err)
			}

			found, err := service.Search(t.Context(), "")
			if err != nil {
				t.Fatal(err)
			}

			offers := 0
			for _, wine := range found {
				offers += len(wine.Offers)
			}
			if offers != test.expectedOffers {
				t.Fatalf("unexpected offers, %d got %d", test.expectedOffers, offers)
			}

			merges, err := service.CountSuggestions(t.Context())
			if err != nil || merges != test.expectedMerges {
				t.Fatalf("unexpected suggestions, %d got %d (%v)", test.expectedMerges, merges, err)
			}
		})
	}
}

// A merge combines the offers, and the next list with the merged spelling finds the kept wine.
func TestServiceMerge(t *testing.T) {
	service := NewService(NewRepository(testutil.NewDatabase(t)))
	other := Row{Producer: "Roulot", Name: "Meursault Tesson", Vintage: 2020, VolumeMl: 750, PriceMicros: 90_000_000}

	if _, err := service.Import(t.Context(), Import{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{tessons}}); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Import(t.Context(), Import{SupplierID: "people/b", SupplierName: "B", Currency: "EUR", Rows: []Row{other}}); err != nil {
		t.Fatal(err)
	}

	suggestions, err := service.Suggestions(t.Context())
	if err != nil || len(suggestions) != 1 {
		t.Fatalf("unexpected suggestions, 1 got %d (%v)", len(suggestions), err)
	}

	if err := service.Merge(t.Context(), suggestions[0].ID); err != nil {
		t.Fatalf("unexpected err, %v", err)
	}

	found, err := service.Search(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}

	if len(found) != 1 || len(found[0].Offers) != 2 || found[0].Name != tessons.Name {
		t.Fatalf("unexpected catalogue after merge, %+v", found)
	}

	// The second supplier sends its list again, with its own spelling.
	summary, err := service.Import(t.Context(), Import{SupplierID: "people/b", SupplierName: "B", Currency: "EUR", Rows: []Row{other}})
	if err != nil {
		t.Fatal(err)
	}

	if summary != (Summary{Rows: 1, Unchanged: 1}) {
		t.Fatalf("unexpected summary, unchanged got %+v", summary)
	}

	if err := service.Merge(t.Context(), suggestions[0].ID); err == nil {
		t.Fatal("unexpected merge of a merged suggestion")
	}
}

func TestServiceDismiss(t *testing.T) {
	service := NewService(NewRepository(testutil.NewDatabase(t)))
	other := Row{Producer: "Roulot", Name: "Meursault Tesson", Vintage: 2020, VolumeMl: 750, PriceMicros: 90_000_000}

	for _, in := range []Import{
		{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{tessons}},
		{SupplierID: "people/b", SupplierName: "B", Currency: "EUR", Rows: []Row{other}},
	} {
		if _, err := service.Import(t.Context(), in); err != nil {
			t.Fatal(err)
		}
	}

	suggestions, err := service.Suggestions(t.Context())
	if err != nil || len(suggestions) != 1 {
		t.Fatalf("unexpected suggestions, 1 got %d (%v)", len(suggestions), err)
	}

	if err := service.Dismiss(t.Context(), suggestions[0].ID); err != nil {
		t.Fatal(err)
	}

	count, err := service.CountSuggestions(t.Context())
	if err != nil || count != 0 {
		t.Fatalf("unexpected suggestions after dismiss, 0 got %d (%v)", count, err)
	}

	wines, err := service.Count(t.Context())
	if err != nil || wines != 2 {
		t.Fatalf("unexpected wines after dismiss, 2 got %d (%v)", wines, err)
	}
}

func TestServicePreview(t *testing.T) {
	service := NewService(NewRepository(testutil.NewDatabase(t)))

	if _, err := service.Import(t.Context(), Import{SupplierID: "people/a", SupplierName: "A", Currency: "EUR", Rows: []Row{puligny, tessons}}); err != nil {
		t.Fatal(err)
	}

	preview, err := service.Preview(t.Context(), "people/a", []Row{
		{Producer: "Leflaive", Name: "Puligny-Montrachet", Vintage: 2019, VolumeMl: 750, PriceMicros: 85_000_000},
		{Producer: "Roulot", Name: "Meursault Tesson", Vintage: 2020, VolumeMl: 750, PriceMicros: 95_000_000},
		{Producer: "Roulot", Name: "Meursault", Vintage: 2020, VolumeMl: 750, PriceMicros: 50_000_000},
	})
	if err != nil {
		t.Fatal(err)
	}

	expected := Summary{Rows: 3, New: 1, Changed: 1, Probable: 1}
	if preview.Summary != expected {
		t.Fatalf("unexpected summary, %+v got %+v", expected, preview.Summary)
	}

	if preview.Changes[0].OldPriceMicros != puligny.PriceMicros {
		t.Fatalf("unexpected old price, %d got %d", puligny.PriceMicros, preview.Changes[0].OldPriceMicros)
	}

	// A preview saves nothing.
	if wines, _ := service.Count(t.Context()); wines != 2 {
		t.Fatalf("unexpected wines after preview, 2 got %d", wines)
	}
}
