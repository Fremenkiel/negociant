package viewmodels

// The data that the "base" layout reads on every page.
type Layout struct {
	Page			Page
	Nav				Nav
	CSRFToken	string
	Flash			*Flash
}

type Page struct {
	Title	string
}

type Nav struct {
	Active,
	Collection		string
	Collections		[]Collection
	ReviewCount		int
}

type Collection struct {
	Key,
	Label,
	Description,
	Href				string
	Count	int
}

// A toast. The JSON names are for the "toast" event of ui.Location.
type Flash struct {
	Kind		string	`json:"kind"`
	Message	string	`json:"message"`
}
