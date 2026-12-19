package document

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
)

// An XLSX file is a zip of XML files. Only the cell values are read:
// the shared strings, and the cells of each sheet. Formats, formulas and styles are ignored.
// The first sheet that has a table is the price list.

type sharedStrings struct {
	Items	[]struct {
		Text	string	`xml:"t"`
		Runs	[]struct {
			Text	string	`xml:"t"`
		}	`xml:"r"`
	}	`xml:"si"`
}

type worksheet struct {
	Rows	[]struct {
		Cells	[]struct {
			Ref				string	`xml:"r,attr"`
			Type			string	`xml:"t,attr"`
			Value			string	`xml:"v"`
			Inline		string	`xml:"is>t"`
		}	`xml:"c"`
	}	`xml:"sheetData>row"`
}

func readXlsx(data []byte) (*Table, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrUnsupported
	}

	var strs sharedStrings
	var sheets []*zip.File

	for _, file := range archive.File {
		switch {
		case file.Name == "xl/sharedStrings.xml":
			if err := decode(file, &strs); err != nil {
				return nil, err
			}
		case path.Dir(file.Name) == "xl/worksheets" && path.Ext(file.Name) == ".xml":
			sheets = append(sheets, file)
		}
	}

	// sheet2.xml goes before sheet10.xml.
	slices.SortFunc(sheets, func(a, b *zip.File) int {
		return sheetNumber(a.Name) - sheetNumber(b.Name)
	})

	texts := make([]string, len(strs.Items))
	for i, item := range strs.Items {
		texts[i] = item.Text
		for _, run := range item.Runs {
			texts[i] += run.Text
		}
	}

	for _, file := range sheets {
		var sheet worksheet
		if err := decode(file, &sheet); err != nil {
			return nil, err
		}

		table, err := fromGrid(sheetGrid(sheet, texts))
		if err == nil {
			return table, nil
		}
	}

	return nil, ErrNoTable
}

// Puts each cell in its column. A row leaves out its empty cells,
// so the column comes from the cell reference, for example "C7".
func sheetGrid(sheet worksheet, texts []string) [][]string {
	grid := make([][]string, 0, len(sheet.Rows))

	for _, row := range sheet.Rows {
		var cells []string

		for _, cell := range row.Cells {
			column := columnIndex(cell.Ref)
			for len(cells) <= column {
				cells = append(cells, "")
			}

			switch cell.Type {
			case "s":
				if i, err := strconv.Atoi(cell.Value); err == nil && i < len(texts) {
					cells[column] = texts[i]
				}
			case "inlineStr":
				cells[column] = cell.Inline
			case "", "n":
				cells[column] = cleanNumber(cell.Value)
			default:
				cells[column] = cell.Value
			}
		}

		grid = append(grid, cells)
	}

	return grid
}

// Excel stores 12.3 as "12.300000000000001". The shortest form is "12.3".
func cleanNumber(value string) string {
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return value
	}

	return strconv.FormatFloat(number, 'f', -1, 64)
}

// "C7" is column 2. "AA1" is column 26.
func columnIndex(ref string) int {
	column := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		column = column * 26 + int(r - 'A' + 1)
	}

	return max(column - 1, 0)
}

func sheetNumber(name string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(path.Base(name), "sheet"), ".xml"))
	return n
}

func decode(file *zip.File, v any) error {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer reader.Close()

	return xml.NewDecoder(io.LimitReader(reader, 64 << 20)).Decode(v)
}
