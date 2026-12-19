package viewmodels

type Contacts struct {
	Layout
	Query			string
	Total			int
	Contacts	[]Contact
}

type Contact struct {
	ID,
	Name,
	Initials,
	Company,
	JobTitle,
	Email,
	Phone			string
}

type ContactPage struct {
	Layout
	Contact	ContactDetail
}

type ContactDetail struct {
	ID,
	Name,
	Initials,
	Company,
	JobTitle			string
	Emails,
	PhoneNumbers	[]string
	Website,
	Address,
	Notes,
	GoogleURL			string
}

// The contact fields of the review form.
type ContactFields struct {
	FirstName,
	LastName,
	Company,
	JobTitle			string
	Emails,
	PhoneNumbers	[]string
	Website,
	Address,
	Notes					string
}

// An existing contact that matches the extracted contact.
type Duplicate struct {
	ID,
	Name,
	Company,
	Email,
	Reason	string
}
