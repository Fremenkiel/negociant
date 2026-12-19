package viewmodels

type Inbox struct {
	Layout
	Filter				string
	ReviewCount		int
	Jobs					[]Job
	Usage					Usage

	// The links between the pages. Empty when there is no such page.
	NewestURL,
	OlderURL			string
}

type Job struct {
	ID,
	Title,
	FileName,
	FileType,
	Kind,
	Status,
	CreatedAt,
	Error			string
}

type Usage struct {
	Model,
	EstimatedCost		string
	RequestsToday		int
}

type JobPage struct {
	Layout
	Job			JobDetail
	Errors	map[string]string
}

// One visit on the review page.
// CardURLs are the photos of the business card. Files lists every uploaded file.
// HasSupplier is true when the page shows the supplier form.
// ContactURL and CatalogueURL are set when the visit is saved.
type JobDetail struct {
	Job
	Context,
	ContactURL,
	CatalogueURL	string
	CardURLs			[]string
	Files					[]Attachment
	Meta					*Meta

	HasSupplier		bool
	Contact				ContactFields
	Duplicate			*Duplicate

	// Note is the last review note for the model.
	Note					string
	PriceLists		[]PriceListFields

	TastedOn			string
	Tastings			[]TastingEntry
}

// One price list of the visit. Prefix starts the name of every form field, for example "p0.".
type PriceListFields struct {
	Prefix,
	Name				string
	Prices			PriceFields
	Mapping			[]MappingRow
	Summary			*ProductSummary
	Products		[]ProductChange
	Errors			map[string]string
}

type PriceFields struct {
	Currency,
	PriceBasis,
	VatPercent		string
	TaxIncluded		bool
}

// One column of the price list. Field is the catalogue field. Sample is a value from the file.
type MappingRow struct {
	Source,
	Field,
	Sample	string
}

type ProductSummary struct {
	Rows,
	New,
	Changed,
	Unchanged,
	Probable,
	Skipped		int
}

// One row of the preview. Change is "new", "changed", "unchanged" or "probable".
// Match is the wine of the catalogue that a "probable" row is probably the same as.
type ProductChange struct {
	Producer,
	Name,
	Vintage,
	Volume,
	NetPrice,
	OldPrice,
	Currency,
	Change,
	Match,
	Score			string
}

type Attachment struct {
	Name,
	Size,
	Role	string
}

type Meta struct {
	Model,
	PromptVersion,
	SchemaVersion,
	SourceHash,
	Tokens,
	Cost,
	Duration			string
}
