package contact

import (
	"context"
	"slices"
	"strings"

	"google.golang.org/api/people/v1"
)

// The fields that the app reads and writes on a Google contact.
const personFields = "names,emailAddresses,phoneNumbers,organizations,urls,addresses,biographies"

type Repository struct {
	people *people.Service
}

var _ repository = (*Repository)(nil)

func NewRepository(p *people.Service) *Repository {
	return &Repository{
		people: p,
	}
}

func (r *Repository) Warmup(ctx context.Context) error {
	_, err := r.people.People.SearchContacts().
		Query("").
		ReadMask("names").
		Context(ctx).
		Do()

	return err
}

func (r *Repository) Search(ctx context.Context, query string) ([]Contact, error) {
	response, err := r.people.People.SearchContacts().
		Query(query).
		ReadMask(personFields).
		PageSize(30).
		Context(ctx).
		Do()

	if err != nil {
		return nil, err
	}

	contacts := make([]Contact, 0, len(response.Results))
	for _, result := range response.Results {
		contacts = append(contacts, fromPerson(result.Person))
	}

	return contacts, nil
}

// Returns the newest contacts of the address book and the number of all contacts.
func (r *Repository) List(ctx context.Context, size int) ([]Contact, int, error) {
	response, err := r.people.People.Connections.List("people/me").
		PersonFields(personFields).
		SortOrder("LAST_MODIFIED_DESCENDING").
		PageSize(int64(size)).
		Context(ctx).
		Do()
	if err != nil {
		return nil, 0, err
	}

	contacts := make([]Contact, 0, len(response.Connections))
	for _, person := range response.Connections {
		contacts = append(contacts, fromPerson(person))
	}

	return contacts, int(response.TotalItems), nil
}

func (r *Repository) Get(ctx context.Context, id string) (Contact, error) {
	person, err := r.people.People.Get(id).
		PersonFields(personFields).
		Context(ctx).
		Do()
	if err != nil {
		return Contact{}, err
	}

	return fromPerson(person), nil
}

// Returns the id of the new contact, for example "people/c123".
func (r *Repository) Create(ctx context.Context, contact Contact) (string, error) {
	person, err := r.people.People.CreateContact(toPerson(&people.Person{}, contact)).
		Context(ctx).
		Do()
	if err != nil {
		return "", err
	}

	return person.ResourceName, nil
}

// Reads the person first, because Google needs its current etag for an update.
func (r *Repository) Update(ctx context.Context, contact Contact) error {
	person, err := r.people.People.Get(contact.ID).
		PersonFields(personFields).
		Context(ctx).
		Do()
	if err != nil {
		return err
	}

	_, err = r.people.People.UpdateContact(contact.ID, toPerson(person, contact)).
		UpdatePersonFields(personFields).
		Context(ctx).
		Do()

	return err
}

func fromPerson(p *people.Person) Contact {
	contact := Contact{
		ID: p.ResourceName,
	}

	if len(p.Names) > 0 {
		contact.FirstName = p.Names[0].GivenName
		contact.LastName = p.Names[0].FamilyName
	}

	if len(p.Organizations) > 0 {
		contact.Company = p.Organizations[0].Name
		contact.JobTitle = p.Organizations[0].Title
	}

	for _, email := range p.EmailAddresses {
		contact.Emails = append(contact.Emails, email.Value)
	}

	for _, phone := range p.PhoneNumbers {
		contact.PhoneNumbers = append(contact.PhoneNumbers, phone.Value)
	}

	if len(p.Urls) > 0 {
		contact.Website = p.Urls[0].Value
	}

	if len(p.Addresses) > 0 {
		contact.Address = p.Addresses[0].FormattedValue
	}

	if len(p.Biographies) > 0 {
		contact.Notes = p.Biographies[0].Value
	}

	return contact
}

// Writes the contact into the person.
// The first name, organization, website, address and biography are changed in place.
// An email or a phone number that the person already has keeps its entry,
// so its label, for example "work" or "mobile", stays.
func toPerson(p *people.Person, c Contact) *people.Person {
	if c.FirstName != "" || c.LastName != "" {
		if len(p.Names) == 0 {
			p.Names = []*people.Name{{}}
		}
		p.Names[0].GivenName = c.FirstName
		p.Names[0].FamilyName = c.LastName
	}

	if c.Company != "" || c.JobTitle != "" {
		if len(p.Organizations) == 0 {
			p.Organizations = []*people.Organization{{}}
		}
		p.Organizations[0].Name = c.Company
		p.Organizations[0].Title = c.JobTitle
	}

	emails := make([]*people.EmailAddress, 0, len(c.Emails))
	for _, value := range c.Emails {
		i := slices.IndexFunc(p.EmailAddresses, func(e *people.EmailAddress) bool {
			return strings.EqualFold(e.Value, value)
		})
		if i >= 0 {
			emails = append(emails, p.EmailAddresses[i])
		} else {
			emails = append(emails, &people.EmailAddress{Value: value})
		}
	}
	p.EmailAddresses = emails

	phones := make([]*people.PhoneNumber, 0, len(c.PhoneNumbers))
	for _, value := range c.PhoneNumbers {
		i := slices.IndexFunc(p.PhoneNumbers, func(e *people.PhoneNumber) bool {
			return e.Value == value
		})
		if i >= 0 {
			phones = append(phones, p.PhoneNumbers[i])
		} else {
			phones = append(phones, &people.PhoneNumber{Value: value})
		}
	}
	p.PhoneNumbers = phones

	if c.Website != "" {
		if len(p.Urls) == 0 {
			p.Urls = []*people.Url{{}}
		}
		p.Urls[0].Value = c.Website
	}

	if c.Address != "" {
		if len(p.Addresses) == 0 {
			p.Addresses = []*people.Address{{}}
		}
		p.Addresses[0].FormattedValue = c.Address
	}

	if c.Notes != "" {
		if len(p.Biographies) == 0 {
			p.Biographies = []*people.Biography{{ContentType: "TEXT_PLAIN"}}
		}
		p.Biographies[0].Value = c.Notes
	}

	return p
}
