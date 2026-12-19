package library

import "context"

// The contacts and the wines each count their collection.
type counter interface {
	Count(ctx context.Context) (int, error)
}

type Service struct {
	contacts	counter
	products	counter
}

func NewService(c, p counter) *Service {
	return &Service{
		contacts: c,
		products: p,
	}
}

// Returns every collection of the library.
// To add a collection, add it here and, if it needs one,
// add a case in "icon-collection" (components/icons.html).
func (s *Service) Collections(ctx context.Context) ([]Collection, error) {
	contacts, err := s.contacts.Count(ctx)
	if err != nil {
		return nil, err
	}

	products, err := s.products.Count(ctx)
	if err != nil {
		return nil, err
	}

	return []Collection{
		{
			Key: KeyContacts,
			Label: "Contacts",
			Description: "Suppliers and reps from visits",
			Href: "/contacts",
			Count: contacts,
		},
		{
			Key: KeyProducts,
			Label: "Catalogue",
			Description: "Wines with their offers, prices and your tastings",
			Href: "/catalogue",
			Count: products,
		},
	}, nil
}
