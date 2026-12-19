package document

import (
	"bytes"
	"encoding/csv"
	"path"
	"strconv"
	"strings"
)

// The most lines of the text above the header that are kept in Table.Before.
const beforeLines = 40

// Reads a CSV or XLSX file. A PDF or an image is read with OCR first, see FromMarkdown.
func Read(name string, data []byte) (*Table, error) {
	switch strings.ToLower(path.Ext(name)) {
	case ".csv", ".txt":
		return readCsv(data)
	case ".xlsx":
		return readXlsx(data)
	case ".xls":
		return nil, ErrOldExcel
	}

	return nil, ErrUnsupported
}

// Reads the tables of the OCR Markdown of a PDF or an image.
// A table that goes on over several pages repeats its header on each page,
// so a table line equal to the header is skipped.
// The text before the first table is kept in Before.
func FromMarkdown(text string) (*Table, error) {
	var grid [][]string
	var before []string

	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)

		if !strings.HasPrefix(line, "|") {
			if len(grid) == 0 && line != "" {
				before = append(before, line)
			}
			continue
		}

		// The line under the header, for example "|---|:---:|".
		if strings.Trim(line, "|-: ") == "" {
			continue
		}

		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		grid = append(grid, cells)
	}

	table, err := fromGrid(grid)
	if err != nil {
		return nil, err
	}

	table.Before = strings.TrimSpace(strings.Join(append(before, table.Before), "\n"))

	return table, nil
}

// Reads a CSV file. A list from a French or German Excel uses ";", so the separator
// is the one of "," and ";" that the first lines have most.
func readCsv(data []byte) (*Table, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))

	head := string(data[:min(len(data), 4096)])

	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	if strings.Count(head, ";") > strings.Count(head, ",") {
		reader.Comma = ';'
	}

	grid, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}

	return fromGrid(grid)
}

// Finds the header row and makes the table.
// The header is not always the first row. Many price lists start with a logo,
// an address and empty rows. The header is the first row that has at least 3 cells
// with text, and at least half the cells of the widest row.
// The rows above it go to Before. Empty rows are left out.
func fromGrid(grid [][]string) (*Table, error) {
	width := 0
	for _, row := range grid {
		width = max(width, len(row))
	}

	header := -1
	for i, row := range grid {
		filled := countFilled(row)
		if filled >= 3 && filled * 2 >= width && i + 1 < len(grid) {
			header = i
			break
		}
	}

	if header < 0 {
		return nil, ErrNoTable
	}

	table := Table{Headers: uniqueHeaders(grid[header], width)}

	var before []string
	for _, row := range grid[:header] {
		if line := strings.TrimSpace(strings.Join(row, " ")); line != "" && len(before) < beforeLines {
			before = append(before, line)
		}
	}
	table.Before = strings.Join(before, "\n")

	for _, row := range grid[header + 1:] {
		if countFilled(row) == 0 || slicesEqual(row, grid[header]) {
			continue
		}

		cells := make([]string, width)
		for i := range row {
			cells[i] = strings.TrimSpace(row[i])
		}
		table.Rows = append(table.Rows, cells)
	}

	return &table, nil
}

// Each header must be unique, because the mapping finds a column by its name.
// An empty header becomes "Column 3", a repeated header "Prix (2)".
func uniqueHeaders(row []string, width int) []string {
	headers := make([]string, width)
	seen := map[string]int{}

	for i := range headers {
		name := ""
		if i < len(row) {
			name = strings.Join(strings.Fields(row[i]), " ")
		}
		if name == "" {
			name = "Column " + strconv.Itoa(i + 1)
		}

		seen[name]++
		if seen[name] > 1 {
			name += " (" + strconv.Itoa(seen[name]) + ")"
		}

		headers[i] = name
	}

	return headers
}

func countFilled(row []string) int {
	count := 0
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			count++
		}
	}

	return count
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if strings.TrimSpace(a[i]) != strings.TrimSpace(b[i]) {
			return false
		}
	}

	return true
}
