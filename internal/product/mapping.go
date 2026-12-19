package product

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/fremenkiel/negociant/internal/document"
)

// The volume of a row without a volume column. Most price lists only show
// the size when it is not the standard bottle.
const defaultVolumeMl = 750

// A vintage from 1900 to 2099 as a separate word.
var vintagePattern = regexp.MustCompile(`\b(19|20)\d{2}\b`)

// The size words of the trade, for a volume column with "Magnum" in place of "150cl".
var volumeWords = map[string]int{
	"demi": 375, "half": 375, "bouteille": 750, "bottle": 750, "btl": 750,
	"magnum": 1500, "jeroboam": 3000, "rehoboam": 4500, "methuselah": 6000, "mathusalem": 6000,
}

// Applies the mapping to every row of the table.
// A row without a name or a price is skipped, for example a heading such as "BOURGOGNE"
// between the wines. The second value is the number of skipped rows.
// The error is a mapping error that the user can fix on the review page.
func Apply(table *document.Table, mapping Mapping) ([]Row, int, error) {
	column := map[string]int{}
	for i, header := range table.Headers {
		field := mapping.Fields[header]
		if _, ok := column[field]; !ok && field != "" && field != FieldIgnore {
			column[field] = i
		}
	}

	if _, ok := column[FieldName]; !ok {
		return nil, 0, ErrMissingName
	}

	if _, ok := column[FieldPrice]; !ok {
		return nil, 0, ErrMissingPrice
	}

	_, hasCase := column[FieldCaseQuantity]
	if mapping.PriceBasis == BasisCase && !hasCase {
		return nil, 0, ErrMissingCase
	}

	_, hasVintage := column[FieldVintage]

	cell := func(row []string, field string) string {
		if i, ok := column[field]; ok {
			return row[i]
		}
		return ""
	}

	var rows []Row
	skipped := 0

	for _, cells := range table.Rows {
		row := Row{
			Sku: cell(cells, FieldSku),
			Lwin: cell(cells, FieldLwin),
			Gtin: cell(cells, FieldGtin),
			Producer: strings.Join(strings.Fields(cell(cells, FieldProducer)), " "),
			Name: strings.Join(strings.Fields(cell(cells, FieldName)), " "),
			Vintage: parseVintage(cell(cells, FieldVintage)),
			VolumeMl: parseVolume(cell(cells, FieldVolume)),
			CaseQuantity: parseQuantity(cell(cells, FieldCaseQuantity)),
		}

		// Without a vintage column, the vintage is often in the name: "Meursault 2019".
		// It is moved out of the name, so the name is the same as in a list with a vintage column.
		if !hasVintage {
			if year := vintagePattern.FindString(row.Name); year != "" {
				row.Vintage, _ = strconv.Atoi(year)
				row.Name = strings.Join(strings.Fields(strings.Replace(row.Name, year, "", 1)), " ")
			}
		}

		price, ok := parsePrice(cell(cells, FieldPrice))
		if !ok || row.Name == "" {
			skipped++
			continue
		}

		if mapping.PriceBasis == BasisCase {
			if row.CaseQuantity == 0 {
				skipped++
				continue
			}
			price /= int64(row.CaseQuantity)
		}

		if mapping.VatPercent > 0 {
			price = int64(math.Round(float64(price) / (1 + mapping.VatPercent / 100)))
		}

		row.PriceMicros = price
		rows = append(rows, row)
	}

	if len(rows) == 0 {
		return nil, skipped, ErrNoRows
	}

	return rows, skipped, nil
}

// Keeps only the columns of the table and only known fields.
// A column that the model did not map is ignored.
func CleanMapping(headers []string, mapping Mapping) Mapping {
	fields := map[string]string{}
	for _, header := range headers {
		field := mapping.Fields[header]
		if !slices.Contains(Fields, field) {
			field = FieldIgnore
		}
		fields[header] = field
	}
	mapping.Fields = fields

	mapping.Currency = strings.ToUpper(strings.TrimSpace(mapping.Currency))

	if mapping.PriceBasis != BasisCase {
		mapping.PriceBasis = BasisBottle
	}

	return mapping
}

// Reads a price such as "12,50 €", "1.234,50", "1,234.50" or "CHF 18.-".
// The last "," or "." is the decimal mark when one or two digits follow it.
// Returns the price in micro units, and false when the cell has no price.
func parsePrice(s string) (int64, bool) {
	s = strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || r == ',' || r == '.' {
			return r
		}
		return -1
	}, s)
	s = strings.Trim(s, ",.")

	if s == "" {
		return 0, false
	}

	// "1.234" is a thousand. "12.3", "12,50" and Excel's "12.300000000000001" are decimals.
	whole, fraction := s, ""
	if i := strings.LastIndexAny(s, ",."); i >= 0 && len(s) - i - 1 != 3 {
		whole, fraction = s[:i], s[i + 1:]
	}

	whole = strings.NewReplacer(",", "", ".", "").Replace(whole)
	fraction = (fraction + "000000")[:6]

	units, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, false
	}

	micros, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, false
	}

	return units * 1_000_000 + micros, true
}

// Reads "2019", "Millésime 2019" or "'19". "NV", "SA" or an empty cell is 0, non-vintage.
func parseVintage(s string) int {
	if year := vintagePattern.FindString(s); year != "" {
		vintage, _ := strconv.Atoi(year)
		return vintage
	}

	if digits := onlyDigits(s); len(digits) == 2 {
		year, _ := strconv.Atoi(digits)
		return 2000 + year
	}

	return 0
}

// Reads "75cl", "0,75 l", "750ml", "1.5L", "Magnum" or "6x75cl".
// A number without a unit is read by its size: 0.75 is litres, 75 is cl, 750 is ml.
// An empty cell is the standard bottle.
func parseVolume(s string) int {
	s = strings.Trim(strings.ToLower(s), " .")
	if s == "" {
		return defaultVolumeMl
	}

	for word, ml := range volumeWords {
		if strings.Contains(s, word) {
			return ml
		}
	}

	// "6x75cl" is 6 bottles of 75 cl.
	if _, after, found := strings.Cut(s, "x"); found {
		s = after
	}

	s = strings.TrimSpace(s)
	number := strings.TrimSpace(strings.TrimRight(s, " abcdefghijklmnopqrstuvwxyz"))
	value, err := strconv.ParseFloat(strings.ReplaceAll(number, ",", "."), 64)
	if err != nil || value <= 0 {
		return defaultVolumeMl
	}

	switch {
	case strings.HasSuffix(s, "ml"):
		return int(math.Round(value))
	case strings.HasSuffix(s, "cl"):
		return int(math.Round(value * 10))
	case strings.HasSuffix(s, "l") || value <= 10:
		return int(math.Round(value * 1000))
	case value <= 100:
		return int(math.Round(value * 10))
	default:
		return int(math.Round(value))
	}
}

// Reads "6", "6 btl" or "6x75cl". A missing quantity is 0.
func parseQuantity(s string) int {
	before, _, _ := strings.Cut(strings.ToLower(s), "x")

	quantity, _ := strconv.Atoi(onlyDigits(before))
	return quantity
}
