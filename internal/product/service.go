package product

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// The number of rows that the review page shows.
const previewSize = 50

// The most offers that one catalogue page shows.
const searchLimit = 500

type repository interface {
	Querier
	InTx(ctx context.Context, fn func(repo Querier) error) error
}

type Service struct {
	repo repository
}

func NewService(r repository) *Service {
	return &Service{
		repo: r,
	}
}

// Shows what an import of the rows would do, without saving anything.
// An empty supplier id is a new supplier, so it has no offers yet.
func (s *Service) Preview(ctx context.Context, supplierID string, rows []Row) (*Preview, error) {
	preview := Preview{}

	for _, row := range rows {
		change, err := s.classify(ctx, s.repo, supplierID, row)
		if err != nil {
			return nil, err
		}

		count(&preview.Summary, change.Kind)

		if len(preview.Changes) < previewSize {
			preview.Changes = append(preview.Changes, change)
		}
	}

	return &preview, nil
}

// Saves the offers of one supplier in one transaction.
//
// A row with a known key is a wine of the catalogue, so its offer is added to that wine.
// This is how the same wine from several suppliers becomes one wine.
// A row without a known key is a new wine. If a wine of the catalogue is probably the same,
// the import saves a merge suggestion for the user. It never merges a probable match by itself.
//
// Each new or changed price adds a row to the price history.
func (s *Service) Import(ctx context.Context, in Import) (Summary, error) {
	if in.SupplierID == "" {
		return Summary{}, ErrMissingSupplier
	}

	var summary Summary

	err := s.repo.InTx(ctx, func(repo Querier) error {
		for _, row := range in.Rows {
			kind, err := s.importRow(ctx, repo, in, row)
			if err != nil {
				return err
			}

			count(&summary, kind)
		}

		return nil
	})

	return summary, err
}

func (s *Service) importRow(ctx context.Context, repo Querier, in Import, row Row) (string, error) {
	keys := Keys(in.SupplierID, row)

	wineID, err := findWine(ctx, repo, keys)
	if err != nil {
		return "", err
	}

	kind := ChangeNew

	if wineID == 0 {
		wine, err := repo.CreateWine(ctx, CreateWineParams{
			Producer: row.Producer,
			Name: row.Name,
			Vintage: int64(row.Vintage),
			VolumeMl: int64(row.VolumeMl),
		})
		if err != nil {
			return "", err
		}
		wineID = wine.ID

		match, score, err := findSimilar(ctx, repo, wine)
		if err != nil {
			return "", err
		}

		if match != nil {
			kind = ChangeProbable
			if err := repo.CreateSuggestion(ctx, CreateSuggestionParams{
				WineID: wine.ID,
				MatchID: match.ID,
				Score: int64(score),
			}); err != nil {
				return "", err
			}
		}
	}

	// A key that is new for this wine is added, so the next list finds it,
	// for example the SKU of a second supplier.
	for _, key := range keys {
		if err := repo.AddWineKey(ctx, AddWineKeyParams{Key: key, WineID: wineID}); err != nil {
			return "", err
		}
	}

	offer, err := repo.GetOffer(ctx, GetOfferParams{SupplierID: in.SupplierID, WineID: wineID})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		offer, err = repo.CreateOffer(ctx, CreateOfferParams{
			WineID: wineID,
			SupplierID: in.SupplierID,
			SupplierName: in.SupplierName,
			SupplierSku: row.Sku,
			PriceMicros: row.PriceMicros,
			Currency: in.Currency,
			CaseQuantity: int64(row.CaseQuantity),
		})
		if err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	default:
		if offer.PriceMicros == row.PriceMicros && offer.Currency == in.Currency {
			kind = ChangeUnchanged
		} else {
			kind = ChangeChanged
		}

		if err := repo.UpdateOffer(ctx, UpdateOfferParams{
			ID: offer.ID,
			SupplierName: in.SupplierName,
			SupplierSku: row.Sku,
			PriceMicros: row.PriceMicros,
			Currency: in.Currency,
			CaseQuantity: int64(row.CaseQuantity),
		}); err != nil {
			return "", err
		}
	}

	if kind == ChangeUnchanged {
		return kind, nil
	}

	return kind, repo.AddPrice(ctx, AddPriceParams{
		OfferID: offer.ID,
		PriceMicros: row.PriceMicros,
		JobID: in.JobID,
	})
}

// Classifies one row the way Import would, without saving it.
func (s *Service) classify(ctx context.Context, repo Querier, supplierID string, row Row) (Change, error) {
	change := Change{Row: row, Kind: ChangeNew}

	wineID, err := findWine(ctx, repo, Keys(supplierID, row))
	if err != nil {
		return change, err
	}

	if wineID == 0 {
		match, score, err := findSimilar(ctx, repo, Wine{
			Producer: row.Producer,
			Name: row.Name,
			Vintage: int64(row.Vintage),
			VolumeMl: int64(row.VolumeMl),
		})
		if err != nil {
			return change, err
		}

		if match != nil {
			change.Kind = ChangeProbable
			change.Match = match
			change.Score = score
		}

		return change, nil
	}

	offer, err := repo.GetOffer(ctx, GetOfferParams{SupplierID: supplierID, WineID: wineID})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// A wine of the catalogue, new for this supplier.
		return change, nil
	case err != nil:
		return change, err
	case offer.PriceMicros == row.PriceMicros:
		change.Kind = ChangeUnchanged
	default:
		change.Kind = ChangeChanged
		change.OldPriceMicros = offer.PriceMicros
	}

	return change, nil
}

// Returns the wine of the first key that is known, or 0 when no key is known.
func findWine(ctx context.Context, repo Querier, keys []string) (int64, error) {
	for _, key := range keys {
		id, err := repo.GetWineIDByKey(ctx, key)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}

		return id, err
	}

	return 0, nil
}

// Returns the most similar other wine with the same vintage and volume,
// or nil when no wine reaches suggestScore.
func findSimilar(ctx context.Context, repo Querier, wine Wine) (*Wine, int, error) {
	candidates, err := repo.GetWinesByVintageAndVolume(ctx, GetWinesByVintageAndVolumeParams{
		Vintage: wine.Vintage,
		VolumeMl: wine.VolumeMl,
	})
	if err != nil {
		return nil, 0, err
	}

	var best *Wine
	bestScore := 0

	for i := range candidates {
		if candidates[i].ID == wine.ID {
			continue
		}

		if score := Similarity(wine, candidates[i]); score >= suggestScore && score > bestScore {
			best, bestScore = &candidates[i], score
		}
	}

	return best, bestScore, nil
}

func count(summary *Summary, kind string) {
	summary.Rows++

	switch kind {
	case ChangeNew:
		summary.New++
	case ChangeChanged:
		summary.Changed++
	case ChangeUnchanged:
		summary.Unchanged++
	case ChangeProbable:
		summary.Probable++
	}
}

// Returns the wines that match the search, each with its offers, cheapest first,
// and the score of its newest tasting. An empty query returns the start of the catalogue.
func (s *Service) Search(ctx context.Context, query string) ([]CatalogueWine, error) {
	rows, err := s.repo.SearchWines(ctx, SearchWinesParams{
		Query: strings.TrimSpace(query),
		Size: searchLimit,
	})
	if err != nil {
		return nil, err
	}

	// The rows are sorted by wine, so the offers of one wine are next to each other.
	var wines []CatalogueWine
	for _, row := range rows {
		if len(wines) == 0 || wines[len(wines) - 1].ID != row.WineID {
			wines = append(wines, CatalogueWine{Wine: Wine{
				ID: row.WineID,
				Producer: row.Producer,
				Name: row.Name,
				Vintage: row.Vintage,
				VolumeMl: row.VolumeMl,
			}, Score: int(row.Score)})
		}

		// A tasted wine without an offer has one row without a supplier.
		if row.SupplierID == "" {
			continue
		}

		last := &wines[len(wines) - 1]
		last.Offers = append(last.Offers, CatalogueOffer{
			SupplierID: row.SupplierID,
			SupplierName: row.SupplierName,
			Currency: row.Currency,
			PriceMicros: row.PriceMicros,
		})
	}

	return wines, nil
}

// Returns one wine with the offers of every supplier and its price history.
func (s *Service) Get(ctx context.Context, id int64) (*WineDetail, error) {
	wine, err := s.repo.GetWine(ctx, id)
	if err != nil {
		return nil, err
	}

	detail := WineDetail{Wine: wine}

	if detail.Offers, err = s.repo.GetOffersByWine(ctx, id); err != nil {
		return nil, err
	}

	if detail.Prices, err = s.repo.GetPricesByWine(ctx, id); err != nil {
		return nil, err
	}

	return &detail, nil
}

func (s *Service) Count(ctx context.Context) (int, error) {
	count, err := s.repo.CountWines(ctx)
	return int(count), err
}

func (s *Service) CountSuggestions(ctx context.Context) (int, error) {
	count, err := s.repo.CountOpenSuggestions(ctx)
	return int(count), err
}

// Returns the open merge suggestions, the most similar first.
func (s *Service) Suggestions(ctx context.Context) ([]Suggestion, error) {
	open, err := s.repo.GetOpenSuggestions(ctx)
	if err != nil {
		return nil, err
	}

	suggestions := make([]Suggestion, 0, len(open))
	for _, o := range open {
		suggestion := Suggestion{ID: o.ID, Score: int(o.Score)}

		if suggestion.Wine, err = s.repo.GetWine(ctx, o.WineID); err != nil {
			return nil, err
		}

		if suggestion.Match, err = s.repo.GetWine(ctx, o.MatchID); err != nil {
			return nil, err
		}

		if suggestion.WineSuppliers, err = s.repo.GetSupplierNames(ctx, o.WineID); err != nil {
			return nil, err
		}

		if suggestion.MatchSuppliers, err = s.repo.GetSupplierNames(ctx, o.MatchID); err != nil {
			return nil, err
		}

		suggestions = append(suggestions, suggestion)
	}

	return suggestions, nil
}

// Merges the new wine of the suggestion into the wine that was in the catalogue first.
// The offers, the tastings and the keys move to the kept wine, so the next price list with the
// spelling of the merged wine is combined without a suggestion.
// A supplier with an offer on both wines keeps the offer of the kept wine.
func (s *Service) Merge(ctx context.Context, id int64) error {
	return s.repo.InTx(ctx, func(repo Querier) error {
		suggestion, err := repo.GetSuggestion(ctx, id)
		if err != nil {
			return err
		}

		if suggestion.Status != "open" {
			return ErrNotOpen
		}

		keep, drop := suggestion.MatchID, suggestion.WineID

		if err := repo.DeleteConflictingOffers(ctx, DeleteConflictingOffersParams{KeepID: keep, DropID: drop}); err != nil {
			return err
		}

		if err := repo.MoveOffers(ctx, MoveOffersParams{KeepID: keep, DropID: drop}); err != nil {
			return err
		}

		if err := repo.MoveWineKeys(ctx, MoveWineKeysParams{KeepID: keep, DropID: drop}); err != nil {
			return err
		}

		if err := repo.MoveTastings(ctx, MoveTastingsParams{KeepID: keep, DropID: drop}); err != nil {
			return err
		}

		return repo.DeleteWine(ctx, drop)
	})
}

// Marks the two wines as different. The pair is never suggested again.
func (s *Service) Dismiss(ctx context.Context, id int64) error {
	return s.repo.DismissSuggestion(ctx, id)
}

// Returns the catalogue wine that is probably the wine, and the similarity in percent.
// A wine with a known name key is the same wine, so its score is 100.
// It returns nil when no wine of the same vintage and volume reaches suggestScore.
func (s *Service) Match(ctx context.Context, wine Wine) (*Wine, int, error) {
	id, err := findWine(ctx, s.repo, Keys("", rowOf(wine)))
	if err != nil {
		return nil, 0, err
	}

	if id != 0 {
		found, err := s.repo.GetWine(ctx, id)
		return &found, 100, err
	}

	return findSimilar(ctx, s.repo, wine)
}

// Returns the id of the wine in the catalogue, and adds the wine when it is not known.
// A tasted wine has no offer yet. Its name key lets the next price list find it.
func (s *Service) Ensure(ctx context.Context, wine Wine) (int64, error) {
	var id int64

	err := s.repo.InTx(ctx, func(repo Querier) error {
		keys := Keys("", rowOf(wine))

		var err error
		if id, err = findWine(ctx, repo, keys); err != nil || id != 0 {
			return err
		}

		created, err := repo.CreateWine(ctx, CreateWineParams{
			Producer: wine.Producer,
			Name: wine.Name,
			Vintage: wine.Vintage,
			VolumeMl: wine.VolumeMl,
		})
		if err != nil {
			return err
		}
		id = created.ID

		for _, key := range keys {
			if err := repo.AddWineKey(ctx, AddWineKeyParams{Key: key, WineID: id}); err != nil {
				return err
			}
		}

		return nil
	})

	return id, err
}

func rowOf(wine Wine) Row {
	return Row{
		Producer: wine.Producer,
		Name: wine.Name,
		Vintage: int(wine.Vintage),
		VolumeMl: int(wine.VolumeMl),
	}
}
