package document

import (
	"archive/zip"
	"bytes"
	"errors"
	"slices"
	"testing"
)

func TestRead(t *testing.T) {
	tests := []struct{
		name							string
		file							string
		data							[]byte
		expectedBefore		string
		expectedHeaders		[]string
		expectedRows			int
		expectedError			error
	} {
		{
			name: "csv_with_letterhead",
			file: "tarif.csv",
			data: []byte("\xef\xbb\xbfDomaine Roulot;;;\n1 rue de Mazeray, Meursault;;;\n;;;\nRéf;Cuvée;Millésime;Prix HT\nA1;Meursault;2019;45,00\n;;;\nA2;Meursault Tessons;2019;\"95,00\"\n"),
			expectedBefore: "Domaine Roulot\n1 rue de Mazeray, Meursault",
			expectedHeaders: []string{"Réf", "Cuvée", "Millésime", "Prix HT"},
			expectedRows: 2,
		},
		{
			name: "csv_with_empty_header",
			file: "list.csv",
			data: []byte("Producer,Wine,,Price,Price\nRoulot,Meursault,red,45,50\n"),
			expectedHeaders: []string{"Producer", "Wine", "Column 3", "Price", "Price (2)"},
			expectedRows: 1,
		},
		{
			name: "xlsx",
			file: "list.xlsx",
			data: testXlsx(t),
			expectedHeaders: []string{"Wine", "Vintage", "Price"},
			expectedRows: 1,
		},
		{
			name: "old_excel",
			file: "list.xls",
			data: []byte("data"),
			expectedError: ErrOldExcel,
		},
		{
			name: "no_table",
			file: "list.csv",
			data: []byte("Hello\nWorld\n"),
			expectedError: ErrNoTable,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			table, err := Read(test.file, test.data)
			if !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if err != nil {
				return
			}

			if table.Before != test.expectedBefore {
				t.Fatalf("unexpected before, %q got %q", test.expectedBefore, table.Before)
			}

			if !slices.Equal(table.Headers, test.expectedHeaders) {
				t.Fatalf("unexpected headers, %q got %q", test.expectedHeaders, table.Headers)
			}

			if len(table.Rows) != test.expectedRows {
				t.Fatalf("unexpected rows, %d got %d: %q", test.expectedRows, len(table.Rows), table.Rows)
			}
		})
	}
}

// A table over two pages repeats its header. The text above the table is the letterhead.
func TestFromMarkdown(t *testing.T) {
	text := `# Maison Example

Tarifs 2026, prix HT départ cave

| Cuvée | Millésime | Prix |
|---|---|---|
| Meursault | 2019 | 45,00 |

| Cuvée | Millésime | Prix |
|:--|:--|--:|
| Meursault Tessons | 2019 | 95,00 |
`

	table, err := FromMarkdown(text)
	if err != nil {
		t.Fatalf("unexpected err, %v", err)
	}

	if table.Before != "# Maison Example\nTarifs 2026, prix HT départ cave" {
		t.Fatalf("unexpected before, %q", table.Before)
	}

	if !slices.Equal(table.Headers, []string{"Cuvée", "Millésime", "Prix"}) {
		t.Fatalf("unexpected headers, %q", table.Headers)
	}

	if len(table.Rows) != 2 || table.Rows[1][0] != "Meursault Tessons" {
		t.Fatalf("unexpected rows, %q", table.Rows)
	}
}

// The smallest XLSX: a shared string table and one sheet with a header and a row.
// The empty cell B2 is left out, as Excel does, and the price has Excel's float noise.
func testXlsx(t *testing.T) []byte {
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)

	files := map[string]string{
		"xl/sharedStrings.xml": `<sst><si><t>Wine</t></si><si><t>Vintage</t></si><si><r><t>Pri</t></r><r><t>ce</t></r></si><si><t>Meursault</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>` +
			`<row><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c></row>` +
			`<row><c r="A2" t="s"><v>3</v></c><c r="C2"><v>45.000000000000007</v></c></row>` +
			`</sheetData></worksheet>`,
	}

	for name, content := range files {
		writer, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		writer.Write([]byte(content))
	}

	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}
