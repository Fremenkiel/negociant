package contact

import (
	"context"
	"strings"
	"sync"
	"time"
)

// The number of contacts that the contacts page shows without a search.
const listLimit = 50

// How long the number of contacts is kept.
// Every page shows it in the sidebar, so it is not read from Google on every page.
const countTTL = 5 * time.Minute

type repository interface {
	Search(ctx context.Context, query string) ([]Contact, error)
	List(ctx context.Context, size int) ([]Contact, int, error)
	Get(ctx context.Context, id string) (Contact, error)
	Create(ctx context.Context, contact Contact) (string, error)
	Update(ctx context.Context, contact Contact) error
}

type Service struct {
	repo repository

	mu				sync.Mutex
	count			int
	countedAt	time.Time
}

func NewService(r repository) *Service {
	return &Service{
		repo: r,
	}
}

func (s *Service) Search(ctx context.Context, query string) ([]Contact, error) {
	if strings.TrimSpace(query) == "" {
		return nil, ErrEmptyQuery
	}

	contacts, err := s.repo.Search(ctx, query)
	if err != nil {
		return nil, err
	}

	return contacts, nil
}

// Returns the newest contacts and the number of all contacts.
func (s *Service) List(ctx context.Context) ([]Contact, int, error) {
	return s.repo.List(ctx, listLimit)
}

// Returns the number of contacts. The number is kept for countTTL.
// Asks Google for one contact only, because the total comes with every page.
func (s *Service) Count(ctx context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.countedAt.IsZero() && time.Since(s.countedAt) < countTTL {
		return s.count, nil
	}

	_, total, err := s.repo.List(ctx, 1)
	if err != nil {
		return 0, err
	}

	s.count = total
	s.countedAt = time.Now()

	return total, nil
}

// The next Count asks Google again.
func (s *Service) resetCount() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.countedAt = time.Time{}
}

func (s *Service) Get(ctx context.Context, id string) (Contact, error) {
	return s.repo.Get(ctx, id)
}

// Finds a contact in the address book that matches the new contact.
// Matches by email first, then by phone number, then by name and company,
// then by the company. See findAtCompany.
// Returns nil when there is no match.
func (s *Service) Lookup(ctx context.Context, contact Contact) (*Duplicate, error) {
	for _, email := range contact.Emails {
		found, err := s.find(ctx, email, func(c Contact) bool { return c.HasEmail(email) })
		if err != nil {
			return nil, err
		}

		if found != nil {
			return found.Duplicate(ReasonEmail), nil
		}
	}

	for _, phone := range contact.PhoneNumbers {
		found, err := s.find(ctx, phone, func(c Contact) bool { return c.HasPhone(phone) })
		if err != nil {
			return nil, err
		}

		if found != nil {
			return found.Duplicate(ReasonPhone), nil
		}
	}

	found, err := s.find(ctx, contact.Name(), func(c Contact) bool { return c.HasNameAndCompany(contact) })
	if err != nil {
		return nil, err
	}

	if found != nil {
		return found.Duplicate(ReasonName), nil
	}

	return s.findAtCompany(ctx, contact)
}

// A company has one contact until a person of the company is known:
//
//   - A company without a person, for example a supplier from a price list, matches a person
//     who works at the company. Only when no person works there does it match a company contact.
//   - A person matches a company contact of the same company, so the empty company
//     contact becomes the contact of that person.
//
// A person never matches another person of the same company. Two colleagues are two contacts.
func (s *Service) findAtCompany(ctx context.Context, contact Contact) (*Duplicate, error) {
	if strings.TrimSpace(contact.Company) == "" {
		return nil, nil
	}

	contacts, err := s.repo.Search(ctx, contact.Company)
	if err != nil {
		return nil, err
	}

	if contact.IsCompany() {
		for _, c := range contacts {
			if !c.IsCompany() && c.HasCompany(contact.Company) {
				return c.Duplicate(ReasonEmployee), nil
			}
		}
	}

	for _, c := range contacts {
		if c.IsCompany() && c.HasCompany(contact.Company) {
			return c.Duplicate(ReasonCompany), nil
		}
	}

	return nil, nil
}

// Creates a new contact in the address book and returns its id.
func (s *Service) Create(ctx context.Context, contact Contact) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	id, err := s.repo.Create(ctx, contact)
	if err != nil {
		return "", err
	}

	s.resetCount()

	return id, nil
}

// Adds the values of the new contact to an existing contact.
// The existing values stay. See Contact.Merge.
func (s *Service) Merge(ctx context.Context, id string, contact Contact) error {
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}

	return s.repo.Update(ctx, existing.Merge(contact))
}

// Searches the address book and returns the first contact that matches.
func (s *Service) find(ctx context.Context, query string, matches func(Contact) bool) (*Contact, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}

	contacts, err := s.repo.Search(ctx, query)
	if err != nil {
		return nil, err
	}

	for _, c := range contacts {
		if matches(c) {
			return &c, nil
		}
	}

	return nil, nil
}
