package document

// One table of a price list.
// Before is the text above the header row, for example the logo text and the address
// of the supplier. The model reads it to find the supplier.
// Every row has the same number of cells as Headers.
type Table struct {
	Before		string
	Headers		[]string
	Rows			[][]string
}

// The first value of a column, or empty when the column is empty in every row.
func (t *Table) Sample(column int) string {
	for _, row := range t.Rows {
		if row[column] != "" {
			return row[column]
		}
	}

	return ""
}
