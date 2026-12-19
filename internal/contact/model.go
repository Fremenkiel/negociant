package contact

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	ReasonEmail	= "Same email address"
	ReasonPhone	= "Same phone number"
	ReasonName	= "Same name and company"
	ReasonCompany		= "Contact of the same company"
	ReasonEmployee	= "Works at the same company"
)

type Contact struct {
	ID						string		`json:"-"`
	FirstName			string		`json:"first_name"`
	LastName			string		`json:"last_name"`
	Company				string		`json:"company"`
	JobTitle			string		`json:"job_title"`
	Emails				[]string	`json:"emails"`
	PhoneNumbers	[]string	`json:"phone_numbers"`
	Website				string		`json:"website"`
	Address				string		`json:"address"`
	Notes					string		`json:"notes"`
}

// An existing contact in the address book that matches a new contact.
type Duplicate struct {
	ID,
	Name,
	Company,
	Email,
	Reason	string
}

func (c *Contact) Name() string {
	return strings.TrimSpace(c.FirstName + " " + c.LastName)
}

func (c *Contact) Email() string {
	if len(c.Emails) == 0 {
		return ""
	}

	return c.Emails[0]
}

func (c *Contact) HasEmail(email string) bool {
	for _, e := range c.Emails {
		if strings.EqualFold(strings.TrimSpace(e), strings.TrimSpace(email)) {
			return true
		}
	}

	return false
}

// Compares the digits only, without leading zeros.
// So "+33 3 80 12 34 56" matches "03 80 12 34 56".
func (c *Contact) HasPhone(phone string) bool {
	digits := onlyDigits(phone)
	if len(digits) < 6 {
		return false
	}

	for _, p := range c.PhoneNumbers {
		other := onlyDigits(p)
		if len(other) < 6 {
			continue
		}

		if strings.HasSuffix(digits, other) || strings.HasSuffix(other, digits) {
			return true
		}
	}

	return false
}

// The company is only compared when both contacts have one.
func (c *Contact) HasNameAndCompany(other Contact) bool {
	if c.Name() == "" || !strings.EqualFold(c.Name(), other.Name()) {
		return false
	}

	if c.Company == "" || other.Company == "" {
		return true
	}

	return strings.EqualFold(c.Company, other.Company)
}

// A company contact has a company and no person, for example a supplier from a price list.
func (c *Contact) IsCompany() bool {
	return c.Name() == "" && c.Company != ""
}

// Compares the companies without case, accents and punctuation,
// so "Domaine Émile Gasteille" and "DOMAINE EMILE GASTEILLE" are the same company.
func (c *Contact) HasCompany(company string) bool {
	return c.Company != "" && foldCompany(c.Company) == foldCompany(company)
}

func (c *Contact) Duplicate(reason string) *Duplicate {
	return &Duplicate{
		ID: c.ID,
		Name: c.Name(),
		Company: c.Company,
		Email: c.Email(),
		Reason: reason,
	}
}

// Trims every field, makes the emails lowercase
// and removes empty or repeated emails and phone numbers.
func (c *Contact) Normalize() {
	c.FirstName = strings.TrimSpace(c.FirstName)
	c.LastName = strings.TrimSpace(c.LastName)
	c.Company = strings.TrimSpace(c.Company)
	c.JobTitle = strings.TrimSpace(c.JobTitle)
	c.Website = strings.TrimSpace(c.Website)
	c.Address = strings.TrimSpace(c.Address)
	c.Notes = strings.TrimSpace(c.Notes)

	emails := c.Emails
	c.Emails = nil
	for _, email := range emails {
		email = strings.ToLower(strings.TrimSpace(email))
		if email != "" && !c.HasEmail(email) {
			c.Emails = append(c.Emails, email)
		}
	}

	phones := c.PhoneNumbers
	c.PhoneNumbers = nil
	for _, phone := range phones {
		phone = strings.TrimSpace(phone)
		if phone != "" && !c.HasPhone(phone) && !slices.Contains(c.PhoneNumbers, phone) {
			c.PhoneNumbers = append(c.PhoneNumbers, phone)
		}
	}
}

// Returns the contact with the values of the new contact added.
// A field that already has a value keeps it, so a merge never removes data.
// New emails and phone numbers are added at the end.
// The new notes are added below the old notes, if they are not there yet.
func (c Contact) Merge(other Contact) Contact {
	merged := Contact{
		ID: c.ID,
		FirstName: cmp.Or(c.FirstName, other.FirstName),
		LastName: cmp.Or(c.LastName, other.LastName),
		Company: cmp.Or(c.Company, other.Company),
		JobTitle: cmp.Or(c.JobTitle, other.JobTitle),
		Emails: slices.Clone(c.Emails),
		PhoneNumbers: slices.Clone(c.PhoneNumbers),
		Website: cmp.Or(c.Website, other.Website),
		Address: cmp.Or(c.Address, other.Address),
		Notes: c.Notes,
	}

	for _, email := range other.Emails {
		if !merged.HasEmail(email) {
			merged.Emails = append(merged.Emails, email)
		}
	}

	for _, phone := range other.PhoneNumbers {
		if !merged.HasPhone(phone) && !slices.Contains(merged.PhoneNumbers, phone) {
			merged.PhoneNumbers = append(merged.PhoneNumbers, phone)
		}
	}

	if other.Notes != "" && !strings.Contains(c.Notes, other.Notes) {
		merged.Notes = strings.TrimSpace(c.Notes + "\n\n" + other.Notes)
	}

	return merged
}

func foldCompany(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
			// The accent of a letter. NFD splits "é" in "e" and the accent.
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}

	return strings.Join(strings.Fields(b.String()), " ")
}

func onlyDigits(s string) string {
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)

	return strings.TrimLeft(digits, "0")
}
