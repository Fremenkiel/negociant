package product

import (
	"fmt"
	"strconv"
)

// The catalogue fields that a column of a price list can map to.
// The order is the order of the options on the review page.
const (
	FieldIgnore				= "ignore"
	FieldSku					= "supplier_sku"
	FieldLwin					= "lwin"
	FieldGtin					= "gtin"
	FieldProducer			= "producer"
	FieldName					= "product_name"
	FieldVintage			= "vintage"
	FieldVolume				= "volume"
	FieldPrice				= "net_price"
	FieldCaseQuantity	= "case_quantity"

	BasisBottle	= "bottle"
	BasisCase		= "case"

	ChangeNew				= "new"
	ChangeChanged		= "changed"
	ChangeUnchanged	= "unchanged"
	// A new wine that is probably a wine of the catalogue. The import suggests a merge.
	ChangeProbable	= "probable"
)

var Fields = []string{
	FieldIgnore,
	FieldSku,
	FieldLwin,
	FieldGtin,
	FieldProducer,
	FieldName,
	FieldVintage,
	FieldVolume,
	FieldPrice,
	FieldCaseQuantity,
}

// How the columns of one price list map to the catalogue.
// Fields has one entry per column name. A column without an entry is ignored.
// The prices are per BasisBottle or per BasisCase.
// VatPercent is 0 when the prices are without VAT, as most producer lists are.
type Mapping struct {
	Fields			map[string]string	`json:"fields"`
	Currency		string						`json:"currency"`
	PriceBasis	string						`json:"price_basis"`
	VatPercent	float64						`json:"vat_percent"`
	TaxIncluded	bool							`json:"tax_included"`
}

// One row of a price list after the mapping.
// The price is per bottle, without VAT, in micro units of the currency.
type Row struct {
	Sku,
	Lwin,
	Gtin,
	Producer,
	Name					string
	Vintage,
	VolumeMl,
	CaseQuantity	int
	PriceMicros		int64
}

// What an import does with one row.
// OldPriceMicros is only set for ChangeChanged. Match is only set for ChangeProbable.
type Change struct {
	Row
	Kind						string
	OldPriceMicros	int64
	Match						*Wine
	Score						int
}

type Summary struct {
	Rows,
	New,
	Changed,
	Unchanged,
	Probable,
	Skipped		int
}

// The result of a preview: the counts of all rows and the first rows only.
type Preview struct {
	Summary	Summary
	Changes	[]Change
}

// The input of an import. The supplier is a Google contact.
type Import struct {
	SupplierID,
	SupplierName,
	Currency,
	JobID					string
	Rows					[]Row
}

// One wine of the catalogue with the offers of every supplier, cheapest first.
// Score is the score of the newest tasting, or 0 when the wine is not tasted.
type CatalogueWine struct {
	Wine
	Offers	[]CatalogueOffer
	Score		int
}

// One wine with its offers, cheapest first, and every logged price, newest first.
type WineDetail struct {
	Wine
	Offers	[]Offer
	Prices	[]GetPricesByWineRow
}

type CatalogueOffer struct {
	SupplierID,
	SupplierName,
	Currency			string
	PriceMicros		int64
}

// Two wines that are probably the same wine.
// Wine is the new wine. Match is the wine that was in the catalogue first, and the merge keeps it.
type Suggestion struct {
	ID						int64
	Score					int
	Wine,
	Match					Wine
	WineSuppliers,
	MatchSuppliers	[]string
}

// Prices are stored in micro units, so 12.5 is 12500000.
func FormatPrice(micros int64) string {
	return fmt.Sprintf("%.2f", float64(micros) / 1e6)
}

// A vintage of 0 is a non-vintage wine.
func FormatVintage(vintage int64) string {
	if vintage == 0 {
		return "NV"
	}

	return strconv.FormatInt(vintage, 10)
}

// 750 is "75 cl", 1500 is "1.5 l".
func FormatVolume(ml int64) string {
	if ml >= 1000 {
		return strconv.FormatFloat(float64(ml) / 1000, 'f', -1, 64) + " l"
	}

	return strconv.FormatFloat(float64(ml) / 10, 'f', -1, 64) + " cl"
}
