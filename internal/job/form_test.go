package job

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/fremenkiel/negociant/internal/tasting"
)

func TestReadContact(t *testing.T) {
	tests := []struct{
		name							string
		form							url.Values
		expectedEmails		int
		expectedMergeInto	string
		expectedErrors		[]string
	} {
		{
			name: "valid",
			form: url.Values{
				"first_name": {" Ada "},
				"emails": {"ADA@domaine.fr", ""},
				"merge_into": {"people/c1"},
			},
			expectedEmails: 1,
			expectedMergeInto: "people/c1",
			expectedErrors: nil,
		},
		{
			name: "invalid_email",
			form: url.Values{
				"first_name": {"Ada"},
				"emails": {"ada-at-domaine.fr"},
			},
			expectedEmails: 1,
			expectedErrors: []string{"emails"},
		},
		{
			name: "invalid_merge_into",
			form: url.Values{
				"merge_into": {"https://example.com"},
			},
			expectedErrors: []string{"form"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			r := newFormRequest(test.form)
			r.ParseForm()

			errs := map[string]string{}
			c, mergeInto := readContact(r, errs)

			if len(c.Emails) != test.expectedEmails {
				t.Fatalf("unexpected email count, %d got %d", test.expectedEmails, len(c.Emails))
			}

			if mergeInto != test.expectedMergeInto && len(test.expectedErrors) == 0 {
				t.Fatalf("unexpected merge_into, %s got %s", test.expectedMergeInto, mergeInto)
			}

			expectErrors(t, errs, test.expectedErrors)
		})
	}
}

// A price list needs a supplier, a kept tasting needs a date, and a visit keeps at least one of the two.
func TestReadVisit(t *testing.T) {
	stored := Visit{
		PriceLists: []PriceList{{FileID: 2}},
		Entries: []tasting.Entry{{Heading: "Tessons", Match: &tasting.Match{Score: 90}}},
	}

	tests := []struct{
		name						string
		stored					Visit
		form						url.Values
		expectedErrors	[]string
	} {
		{
			name: "valid",
			stored: stored,
			form: url.Values{
				"company": {"Domaine Roulot"},
				"p0.currency": {"eur"}, "p0.price_basis": {"case"}, "p0.map.Prix": {"net_price"},
				"tasted_on": {"2026-12-18"},
				"t0.name": {"Meursault Tessons"}, "t0.volume_ml": {"750"}, "t0.use_match": {"true"},
			},
			expectedErrors: nil,
		},
		{
			name: "no_supplier_for_the_price_list",
			stored: stored,
			form: url.Values{
				"p0.currency": {"EUR"}, "p0.price_basis": {"bottle"},
				"t0.skip": {"true"}, "t0.volume_ml": {"750"},
			},
			expectedErrors: []string{"form"},
		},
		{
			name: "invalid_list_and_tasting",
			stored: stored,
			form: url.Values{
				"company": {"Domaine Roulot"},
				"p0.currency": {"EURO"}, "p0.price_basis": {"glass"}, "p0.map.Prix": {"price"},
				"t0.volume_ml": {"0"}, "t0.score": {"101"},
			},
			expectedErrors: []string{"p0.currency", "p0.price_basis", "p0.mapping", "tasted_on", "t0.volume_ml", "t0.score", "t0.name"},
		},
		{
			name: "nothing_kept",
			stored: Visit{Entries: stored.Entries},
			form: url.Values{"t0.skip": {"true"}, "t0.volume_ml": {"750"}},
			expectedErrors: []string{"form"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			visit, _, errs := readVisit(newFormRequest(test.form), test.stored)

			expectErrors(t, errs, test.expectedErrors)

			if test.expectedErrors != nil {
				return
			}

			if visit.PriceLists[0].FileID != 2 || visit.PriceLists[0].Mapping.Currency != "EUR" {
				t.Fatalf("unexpected price list, %+v", visit.PriceLists[0])
			}

			if entry := visit.Entries[0]; entry.Heading != "Tessons" || !entry.UseMatch {
				t.Fatalf("unexpected entry, %+v", entry)
			}
		})
	}
}

// Each field takes only its own file types.
func TestReadCapture(t *testing.T) {
	tests := []struct{
		name,
		field,
		fileName				string
		data						[]byte
		expectedErrors	[]string
	} {
		{name: "card", field: "cards", fileName: "card.png", data: testImage},
		{name: "card_pdf", field: "cards", fileName: "card.pdf", data: []byte("%PDF-1.7\n"), expectedErrors: []string{"cards"}},
		{name: "price_list_csv", field: "price_lists", fileName: "tarif.csv", data: []byte(testPriceList)},
		{name: "price_list_xls", field: "price_lists", fileName: "tarif.xls", data: []byte("\xd0\xcf\x11\xe0"), expectedErrors: []string{"price_lists"}},
		{name: "notes_pdf", field: "notes", fileName: "notes.pdf", data: []byte("%PDF-1.7\n")},
		{name: "notes_zip", field: "notes", fileName: "notes.zip", data: []byte("PK\x03\x04"), expectedErrors: []string{"notes"}},
		{name: "bottle", field: "bottles", fileName: "bottle.png", data: testImage},
		{name: "bottle_text", field: "bottles", fileName: "bottle.txt", data: []byte("Tessons"), expectedErrors: []string{"bottles"}},
		{name: "nothing", field: "", expectedErrors: []string{"form"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var b bytes.Buffer
			writer := multipart.NewWriter(&b)
			writer.WriteField("context", "Tasting in Meursault.")

			if test.field != "" {
				part, err := writer.CreateFormFile(test.field, test.fileName)
				if err != nil {
					t.Fatal(err)
				}
				part.Write(test.data)
			}
			writer.Close()

			r := httptest.NewRequest(http.MethodPost, "/jobs", &b)
			r.Header.Set("Content-Type", writer.FormDataContentType())

			capture, errs := readCapture(httptest.NewRecorder(), r)

			expectErrors(t, errs, test.expectedErrors)

			if capture.Context != "Tasting in Meursault." && test.field != "" {
				t.Fatalf("unexpected context, %q", capture.Context)
			}
		})
	}
}

func newFormRequest(form url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/jobs/1", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return r
}

func expectErrors(t *testing.T, errs map[string]string, expected []string) {
	t.Helper()

	if len(errs) != len(expected) {
		t.Fatalf("unexpected errors, %v got %v", expected, errs)
	}

	for _, field := range expected {
		if errs[field] == "" {
			t.Fatalf("missing error for %s, got %v", field, errs)
		}
	}
}
