package library

const (
	KeyContacts	= "contacts"
	KeyProducts	= "products"
)

// One type of data that the app collects, for example contacts.
type Collection struct {
	Key,
	Label,
	Description,
	Href				string
	Count				int
}
