package job

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/tasting"
)

// The longest time that one job can take.
const jobTimeout = 2 * time.Minute

// How long a completed job is kept. The age counts from the completion,
// so a job that waited a week for its review is not deleted the moment it is saved.
const retention = 3 * 24 * time.Hour

// How often the worker deletes the completed jobs that are older than retention.
const cleanupInterval = time.Hour

// The prompt version of an OCR request in llm_usage, so the usage panel counts it.
const ocrPromptVersion = "ocr"

// Starts one worker that processes the jobs one at a time, oldest first.
// The jobs wait in the database, so a job that was waiting when the server stopped
// is processed at the next start.
// The worker also deletes old completed jobs at the start and then every cleanupInterval.
func (s *Service) StartWorker(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(cleanupInterval)
		defer ticker.Stop()

		s.deleteExpired(ctx, time.Now())

		for {
			s.drain(ctx)

			select {
			case <-s.wake:
			case now := <-ticker.C:
				s.deleteExpired(ctx, now)
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Deletes the jobs that were completed more than retention before now.
// A job in any other status waits for the user, so it is never deleted.
// The llm_usage rows stay, so the cost of a day stays correct.
func (s *Service) deleteExpired(ctx context.Context, now time.Time) {
	deleted, err := s.repo.DeleteCompletedBefore(ctx, now.Add(-retention).Unix())
	if err != nil {
		logger.LogError(
			"job/worker",
			"error returned while deleting completed jobs",
			slog.Any("error", err),
			)
		return
	}

	if deleted > 0 {
		logger.LogInfo(
			"job/worker",
			"completed jobs deleted",
			slog.Int64("count", deleted),
			)
	}
}

// Wakes the worker up. A worker that is already awake reads the new job too,
// so the signal is dropped when one is already waiting.
func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Processes the waiting jobs until none is left.
func (s *Service) drain(ctx context.Context) {
	for ctx.Err() == nil {
		job, err := s.repo.GetNextJob(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return
		}
		if err != nil {
			logger.LogError(
				"job/worker",
				"error returned while getting the next job",
				slog.Any("error", err),
				)
			return
		}

		// A job that can not leave the queue would be read again and again.
		if err := s.run(ctx, job.ID); err != nil {
			return
		}
	}
}

// Processes one job. If it fails, the job gets the status "failed" and the error.
// If the server stops during the job, the job stays "processing"
// and the worker processes it again at the next start.
// The error is only returned when the failed status can not be saved.
func (s *Service) run(ctx context.Context, id string) error {
	jobCtx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()

	err := s.process(jobCtx, id)
	if err == nil || ctx.Err() != nil {
		return nil
	}

	logger.LogError(
		"job/worker",
		"error returned while processing job",
		slog.String("job_id", id),
		slog.Any("error", err),
		)

	if err := s.repo.UpdateJobStatus(ctx, UpdateJobStatusParams{
		ID: id,
		Status: StatusFailed,
		Error: err.Error(),
	}); err != nil {
		logger.LogError(
			"job/worker",
			"error returned while saving failed status",
			slog.String("job_id", id),
			slog.Any("error", err),
			)
		return err
	}

	return nil
}

// Marks the job as processing and runs the visit pipeline.
func (s *Service) process(ctx context.Context, id string) error {
	if err := s.repo.UpdateJobStatus(ctx, UpdateJobStatusParams{
		ID: id,
		Status: StatusProcessing,
	}); err != nil {
		return err
	}

	job, err := s.repo.GetJob(ctx, id)
	if err != nil {
		return err
	}

	if job.Kind != KindVisit {
		return ErrUnsupportedKind
	}

	return s.processVisit(ctx, job)
}

// The pipeline of one visit:
//
//  1. Read the PDFs and the photos of the price lists with OCR.
//  2. Read the supplier from the business card.
//  3. Map the columns of each price list. The model also reads the supplier from the letterhead.
//  4. Read the tasting notes and the bottles, and find each wine in the catalogue or on a price list.
//  5. Look up the supplier in the address book, and save the visit for review.
//
// Each step is one stateless model request. Code joins the results. The model never saves anything.
// A rework only does step 3 again, with the corrections and the note of the user.
func (s *Service) processVisit(ctx context.Context, job Job) error {
	files, err := s.repo.GetJobFiles(ctx, job.ID)
	if err != nil {
		return err
	}

	for i := range files {
		if err := s.readText(ctx, &files[i]); err != nil {
			return err
		}
	}

	visit := job.Visit()
	rework := visit.Note != ""

	if !rework {
		visit = Visit{TastedOn: time.Unix(job.CreatedAt, 0).Format(time.DateOnly)}

		if visit.Supplier, err = s.readCard(ctx, job, files); err != nil {
			return err
		}
	}

	rows, err := s.mapPriceLists(ctx, job, files, &visit, rework)
	if err != nil {
		return err
	}

	if !rework {
		if visit.Entries, err = s.readTastings(ctx, job, files, rows); err != nil {
			return err
		}
	}

	var duplicateJson string
	if visit.HasSupplier() {
		duplicate, err := s.contact.Lookup(ctx, visit.Supplier)
		if err != nil {
			return err
		}

		if duplicate != nil {
			b, err := json.Marshal(duplicate)
			if err != nil {
				return err
			}
			duplicateJson = string(b)
		}
	}

	// The note stays, so the review page shows it, and a retry sends it again.
	result, err := json.Marshal(visit)
	if err != nil {
		return err
	}

	return s.repo.UpdateJobResult(ctx, UpdateJobResultParams{
		ID: job.ID,
		Result: string(result),
		Duplicate: duplicateJson,
	})
}

// Reads the rep from the photos of the business card. A visit without a card has no rep.
func (s *Service) readCard(ctx context.Context, job Job, files []JobFile) (contact.Contact, error) {
	var images []contact.Image
	for _, file := range files {
		if file.Role == RoleCard {
			images = append(images, contact.Image{
				Label: cardLabel(len(images)),
				Image: llm.Image{MimeType: file.MimeType, Data: file.Data},
			})
		}
	}

	if len(images) == 0 {
		return contact.Contact{}, nil
	}

	response, err := s.llm.Extract(ctx, contact.ExtractRequest(job.Context, nil, images))
	if err != nil {
		return contact.Contact{}, err
	}

	// The tokens are paid for, even if the result below is not usable.
	if err := s.usage.Log(ctx, job.ID, contact.ExtractPromptVersion, response); err != nil {
		return contact.Contact{}, err
	}

	var rep contact.Contact
	if err := json.Unmarshal(response.Content, &rep); err != nil {
		return contact.Contact{}, errors.Join(llm.ErrInvalidResponse, err)
	}
	rep.Normalize()

	return rep, nil
}

// Maps the columns of each price list and adds the supplier of the letterhead to the visit.
// The model sees the headers and a few sample rows, never the whole list.
// Returns the rows of every list, so a tasted wine can be found on a list that is not imported yet.
//
// The rep of the card keeps the fields that it has. The letterhead only fills the empty fields,
// for example the address and the website of the company.
// In a rework, the model starts from the corrections of the user, so its supplier replaces the supplier.
func (s *Service) mapPriceLists(ctx context.Context, job Job, files []JobFile, visit *Visit, rework bool) ([]product.Row, error) {
	var lists []PriceList
	var rows []product.Row

	for _, file := range files {
		if file.Role != RolePriceList {
			continue
		}

		table, err := tableOf(file)
		if err != nil {
			return nil, err
		}

		var review *product.Review
		if rework && len(lists) < len(visit.PriceLists) {
			review = &product.Review{
				Note: visit.Note,
				Current: product.NewMapResult(visit.Supplier, visit.PriceLists[len(lists)].Mapping, table.Headers),
			}
		}

		request, err := product.MapRequest(job.Context, table, review)
		if err != nil {
			return nil, err
		}

		response, err := s.llm.Extract(ctx, request)
		if err != nil {
			return nil, err
		}

		// The tokens are paid for, even if the result below is not usable.
		if err := s.usage.Log(ctx, job.ID, product.MapPromptVersion, response); err != nil {
			return nil, err
		}

		var extracted product.MapResult
		if err := json.Unmarshal(response.Content, &extracted); err != nil {
			return nil, errors.Join(llm.ErrInvalidResponse, err)
		}
		extracted.Supplier.Normalize()

		if rework && len(lists) == 0 {
			visit.Supplier = extracted.Supplier
		} else {
			visit.Supplier = visit.Supplier.Merge(extracted.Supplier)
		}

		mapping := extracted.Mapping(table.Headers)
		lists = append(lists, PriceList{FileID: file.ID, Mapping: mapping})

		// A mapping that is not usable gives no rows. The review page shows its error.
		listRows, _, _ := product.Apply(table, mapping)
		rows = append(rows, listRows...)
	}

	visit.PriceLists = lists

	return rows, nil
}

// Reads the tasting notes and the bottle photos, and finds each tasted wine.
// The bottles are sent first, so the model numbers them from 1. The notes follow.
// The worker only suggests the wine. The user confirms it on the review page.
func (s *Service) readTastings(ctx context.Context, job Job, files []JobFile, rows []product.Row) ([]tasting.Entry, error) {
	var documents []tasting.Document
	var images []tasting.Image
	// The file id of each image, in the order the images are sent. A note page is 0.
	var bottleIDs []int64

	for _, file := range files {
		if file.Role != RoleBottle && file.Role != RoleNotes {
			continue
		}

		if strings.HasPrefix(file.MimeType, "image/") {
			images = append(images, tasting.Image{
				Label: imageLabel(file),
				Image: llm.Image{MimeType: file.MimeType, Data: file.Data},
			})

			bottleID := file.ID
			if file.Role != RoleBottle {
				bottleID = 0
			}
			bottleIDs = append(bottleIDs, bottleID)
			continue
		}

		text := string(file.Data)
		if file.MimeType == mimePdf {
			text = file.Text
		}
		documents = append(documents, tasting.Document{Name: file.Name, Text: text})
	}

	if len(images) == 0 && len(documents) == 0 {
		return nil, nil
	}

	response, err := s.llm.Extract(ctx, tasting.ExtractRequest(job.Context, documents, images))
	if err != nil {
		return nil, err
	}

	// The tokens are paid for, even if the result below is not usable.
	if err := s.usage.Log(ctx, job.ID, tasting.ExtractPromptVersion, response); err != nil {
		return nil, err
	}

	var extracted tasting.ExtractResult
	if err := json.Unmarshal(response.Content, &extracted); err != nil {
		return nil, errors.Join(llm.ErrInvalidResponse, err)
	}

	var entries []tasting.Entry
	for _, item := range extracted.Tastings {
		entry := item.Entry(bottleIDs)

		if entry.Match, err = s.match(ctx, entry.Wine, rows); err != nil {
			return nil, err
		}
		entry.UseMatch = entry.Match != nil

		entries = append(entries, entry)
	}

	return entries, nil
}

// Returns the wine that is most probably the tasted wine: a wine of the catalogue,
// or a row of a price list of the same visit. The catalogue wins when both are as similar.
func (s *Service) match(ctx context.Context, wine tasting.Wine, rows []product.Row) (*tasting.Match, error) {
	found, score, err := s.product.Match(ctx, productWine(wine))
	if err != nil {
		return nil, err
	}

	row, rowScore := product.MatchRows(productWine(wine), rows)

	switch {
	case row != nil && rowScore > score:
		return &tasting.Match{
			Wine: tasting.Wine{Producer: row.Producer, Name: row.Name, Vintage: row.Vintage, VolumeMl: row.VolumeMl},
			Score: rowScore,
			Listed: true,
		}, nil
	case found != nil:
		return &tasting.Match{
			Wine: tasting.Wine{Producer: found.Producer, Name: found.Name, Vintage: int(found.Vintage), VolumeMl: int(found.VolumeMl)},
			Score: score,
		}, nil
	}

	return nil, nil
}

// A PDF is always read with OCR. A photo is only read with OCR when it is a price list.
// A photo of a card, a bottle or a note goes to the model as an image.
func needsOCR(file JobFile) bool {
	return file.MimeType == mimePdf ||
		file.Role == RolePriceList && strings.HasPrefix(file.MimeType, "image/")
}

// Reads a PDF, or the photo of a price list, with OCR and stores its Markdown on the file.
// A file that has its text already is not read again, so a retry does not pay for the OCR twice.
// Any other file is left as it is.
func (s *Service) readText(ctx context.Context, file *JobFile) error {
	if !needsOCR(*file) || file.Text != "" {
		return nil
	}

	response, err := s.llm.OCR(ctx, llm.Document{MimeType: file.MimeType, Data: file.Data})
	if err != nil {
		return err
	}

	// The pages are paid for, even if the text below can not be saved.
	if err := s.usage.Log(ctx, file.JobID, ocrPromptVersion, response); err != nil {
		return err
	}

	if strings.TrimSpace(response.Text) == "" {
		return ErrEmptyDocument
	}

	file.Text = response.Text

	return s.repo.UpdateJobFileText(ctx, UpdateJobFileTextParams{
		ID: file.ID,
		Text: file.Text,
	})
}

// The first photo of a card is the front, as the contact prompt expects. The second is the back.
func cardLabel(index int) string {
	switch index {
	case 0:
		return "front of the business card"
	case 1:
		return "back of the business card"
	default:
		return "business card photo"
	}
}

func imageLabel(file JobFile) string {
	if file.Role == RoleBottle {
		return "bottle photo"
	}

	return "tasting notes \"" + strings.ReplaceAll(file.Name, "\"", "'") + "\""
}
