package viewmodels

// One group of WSET fields, for example "Palate".
type NoteSection struct {
	Title		string
	Fields	[]NoteField
}

// One WSET field. Name is the name of the form field, for example "t0.acidity".
// A field with Options is a select. A field without Options is free text.
type NoteField struct {
	Name,
	Label,
	Value			string
	Options		[]string
}

// One tasted wine on the review page of a visit.
// Prefix starts the name of every form field of the entry, for example "t0.".
// Match is the wine that the worker found, and UseMatch is true when it is chosen.
type TastingEntry struct {
	Prefix,
	Heading,
	Producer,
	Name,
	Vintage,
	VolumeMl,
	Thoughts,
	Score				string
	Skip,
	UseMatch		bool
	BottleURLs	[]string
	Match				*WineMatch
	Sections		[]NoteSection
	Errors			map[string]string
}

// Listed is true when the wine is on a price list of the same visit, and not in the catalogue yet.
type WineMatch struct {
	Label,
	Score		string
	Listed	bool
}
