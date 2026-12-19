package viewmodels

type Catalogue struct {
	Layout
	Query					string
	Total					int
	MergeCount		int
	Products			[]Product
}

// One wine with the offers of every supplier, cheapest first.
// URL opens the wine page. Score is the score of the newest tasting, "" when the wine is not tasted.
type Product struct {
	ID,
	URL,
	Producer,
	Name,
	Vintage,
	Volume,
	Score			string
	Offers		[]Offer
}

type Offer struct {
	Supplier,
	SupplierURL,
	NetPrice,
	Currency		string
}

// One wine: its offers, its price history and every tasting of it.
// ImageURL is the bottle photo of the newest tasting with a photo, "" without one.
type WinePage struct {
	Layout
	Wine			Product
	ImageURL	string
	Offers		[]WineOffer
	Prices		[]PricePoint
	Tastings	[]WineTasting
}

type WineOffer struct {
	Supplier,
	SupplierURL,
	NetPrice,
	Currency,
	UpdatedAt		string
}

type PricePoint struct {
	Supplier,
	SupplierURL,
	NetPrice,
	Currency,
	Date				string
}

// One tasting of the wine. Sections has only the noted WSET fields.
// Errors belong to the review form of this tasting.
type WineTasting struct {
	ID,
	TastedOn,
	Heading,
	Thoughts,
	Score,
	ImageURL	string
	Sections	[]NoteSection
	Errors		map[string]string
}

type Merges struct {
	Layout
	Suggestions	[]Suggestion
}

// Two wines that are probably the same wine. The merge keeps Match.
type Suggestion struct {
	ID,
	Score		string
	Wine,
	Match		WineSummary
}

type WineSummary struct {
	Producer,
	Name,
	Vintage,
	Volume,
	Suppliers	string
}
