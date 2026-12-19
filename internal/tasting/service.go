package tasting

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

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

// Saves the tastings of one job in one transaction.
// Each entry already has the id of its catalogue wine. See job.Service.Save.
func (s *Service) Save(ctx context.Context, in Save) error {
	if _, err := time.Parse(time.DateOnly, in.TastedOn); err != nil {
		return ErrInvalidDate
	}

	if len(in.Entries) == 0 {
		return ErrNoTastings
	}

	return s.repo.InTx(ctx, func(repo Querier) error {
		for _, entry := range in.Entries {
			notes, err := json.Marshal(entry.Notes.Clean())
			if err != nil {
				return err
			}

			// A tasting without a bottle photo has an empty image, not NULL.
			image := entry.Image
			if image == nil {
				image = []byte{}
			}

			if _, err := repo.CreateTasting(ctx, CreateTastingParams{
				WineID: entry.WineID,
				TastedOn: in.TastedOn,
				Heading: entry.Heading,
				Notes: string(notes),
				Thoughts: strings.TrimSpace(entry.Thoughts),
				Score: int64(entry.Score),
				Image: image,
				ImageType: entry.ImageType,
				JobID: in.JobID,
			}); err != nil {
				return err
			}
		}

		return nil
	})
}

// Returns the tastings of one wine, newest first.
func (s *Service) ByWine(ctx context.Context, wineID int64) ([]Tasting, error) {
	rows, err := s.repo.GetTastingsByWine(ctx, wineID)
	if err != nil {
		return nil, err
	}

	tastings := make([]Tasting, len(rows))
	for i, row := range rows {
		tastings[i] = Tasting{
			ID: row.ID,
			WineID: row.WineID,
			TastedOn: row.TastedOn,
			Heading: row.Heading,
			Thoughts: row.Thoughts,
			Score: int(row.Score),
			Notes: readNotes(row.Notes),
			Image: row.HasImage == 1,
		}
	}

	return tastings, nil
}

// Returns the bottle photo of a tasting. The data is empty when the tasting has no photo.
func (s *Service) GetImage(ctx context.Context, id int64) (GetTastingImageRow, error) {
	return s.repo.GetTastingImage(ctx, id)
}

// Changes the thoughts and the score of a saved tasting, and returns the id of its wine.
// The notes stay as they are.
func (s *Service) UpdateReview(ctx context.Context, id int64, thoughts string, score int) (int64, error) {
	return s.repo.UpdateReview(ctx, UpdateReviewParams{
		ID: id,
		Thoughts: strings.TrimSpace(thoughts),
		Score: int64(score),
	})
}

// A note that can not be read is shown as empty. The row is still a tasting.
func readNotes(text string) Notes {
	notes := Notes{}
	json.Unmarshal([]byte(text), &notes)

	return notes
}
