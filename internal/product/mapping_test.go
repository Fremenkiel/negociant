package product

import (
	"errors"
	"testing"

	"github.com/fremenkiel/negociant/internal/document"
)

func TestParsePrice(t *testing.T) {
	tests := []struct{
		input			string
		expected	int64
		ok				bool
	} {
		{input: "12,50 €", expected: 12_500_000, ok: true},
		{input: "12.5", expected: 12_500_000, ok: true},
		{input: "1.234,50", expected: 1_234_500_000, ok: true},
		{input: "1,234.50", expected: 1_234_500_000, ok: true},
		{input: "1.234", expected: 1_234_000_000, ok: true},
		{input: "CHF 18.-", expected: 18_000_000, ok: true},
		{input: "12.300000000000001", expected: 12_300_000, ok: true},
		{input: "sur demande", expected: 0, ok: false},
		{input: "", expected: 0, ok: false},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			price, ok := parsePrice(test.input)

			if price != test.expected || ok != test.ok {
				t.Fatalf("unexpected price, %d %v got %d %v", test.expected, test.ok, price, ok)
			}
		})
	}
}

func TestParseVolume(t *testing.T) {
	tests := []struct{
		input			string
		expected	int
	} {
		{input: "75cl", expected: 750},
		{input: "75 cl.", expected: 750},
		{input: "0,75 l", expected: 750},
		{input: "750ml", expected: 750},
		{input: "1.5L", expected: 1500},
		{input: "Magnum", expected: 1500},
		{input: "6x75cl", expected: 750},
		{input: "37,5", expected: 375},
		{input: "", expected: 750},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if volume := parseVolume(test.input); volume != test.expected {
				t.Fatalf("unexpected volume, %d got %d", test.expected, volume)
			}
		})
	}
}

func TestParseVintage(t *testing.T) {
	tests := []struct{
		input			string
		expected	int
	} {
		{input: "2019", expected: 2019},
		{input: "Millésime 2019", expected: 2019},
		{input: "'19", expected: 2019},
		{input: "NV", expected: 0},
		{input: "", expected: 0},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			if vintage := parseVintage(test.input); vintage != test.expected {
				t.Fatalf("unexpected vintage, %d got %d", test.expected, vintage)
			}
		})
	}
}

func TestApply(t *testing.T) {
	table := &document.Table{
		Headers: []string{"Réf", "Domaine", "Cuvée", "Format", "Carton", "Prix HT"},
		Rows: [][]string{
			{"", "BOURGOGNE", "", "", "", ""},
			{"A1", "Domaine Roulot", "Meursault 2019", "75cl", "6", "270,00"},
			{"A2", "Domaine Roulot", "Meursault Tessons 2020", "Magnum", "3", "300,00"},
		},
	}

	fields := map[string]string{
		"Réf": FieldSku,
		"Domaine": FieldProducer,
		"Cuvée": FieldName,
		"Format": FieldVolume,
		"Carton": FieldCaseQuantity,
		"Prix HT": FieldPrice,
	}

	tests := []struct{
		name							string
		mapping						Mapping
		expectedRows			[]Row
		expectedSkipped		int
		expectedError			error
	} {
		{
			name: "case_prices_and_vintage_in_name",
			mapping: Mapping{Fields: fields, Currency: "EUR", PriceBasis: BasisCase},
			expectedRows: []Row{
				{Sku: "A1", Producer: "Domaine Roulot", Name: "Meursault", Vintage: 2019, VolumeMl: 750, CaseQuantity: 6, PriceMicros: 45_000_000},
				{Sku: "A2", Producer: "Domaine Roulot", Name: "Meursault Tessons", Vintage: 2020, VolumeMl: 1500, CaseQuantity: 3, PriceMicros: 100_000_000},
			},
			expectedSkipped: 1,
		},
		{
			name: "vat_included",
			mapping: Mapping{Fields: fields, Currency: "EUR", PriceBasis: BasisCase, VatPercent: 20},
			expectedRows: []Row{
				{Sku: "A1", Producer: "Domaine Roulot", Name: "Meursault", Vintage: 2019, VolumeMl: 750, CaseQuantity: 6, PriceMicros: 37_500_000},
				{Sku: "A2", Producer: "Domaine Roulot", Name: "Meursault Tessons", Vintage: 2020, VolumeMl: 1500, CaseQuantity: 3, PriceMicros: 83_333_333},
			},
			expectedSkipped: 1,
		},
		{
			name: "missing_price",
			mapping: Mapping{Fields: map[string]string{"Cuvée": FieldName}, PriceBasis: BasisBottle},
			expectedError: ErrMissingPrice,
		},
		{
			name: "case_without_quantity",
			mapping: Mapping{Fields: map[string]string{"Cuvée": FieldName, "Prix HT": FieldPrice}, PriceBasis: BasisCase},
			expectedError: ErrMissingCase,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rows, skipped, err := Apply(table, test.mapping)
			if !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if err != nil {
				return
			}

			if skipped != test.expectedSkipped {
				t.Fatalf("unexpected skipped, %d got %d", test.expectedSkipped, skipped)
			}

			if len(rows) != len(test.expectedRows) {
				t.Fatalf("unexpected rows, %v got %v", test.expectedRows, rows)
			}

			for i := range rows {
				if rows[i] != test.expectedRows[i] {
					t.Fatalf("unexpected row, %+v got %+v", test.expectedRows[i], rows[i])
				}
			}
		})
	}
}
