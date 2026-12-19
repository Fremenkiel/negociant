package job

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/document"
	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/usage"
)

// The number of jobs on one page of the inbox.
const pageSize = 50

type repository interface {
	Querier
	InTx(ctx context.Context, fn func(repo Querier) error) error
}

type contactService interface {
	Lookup(ctx context.Context, contact contact.Contact) (*contact.Duplicate, error)
	Create(ctx context.Context, contact contact.Contact) (string, error)
	Merge(ctx context.Context, id string, contact contact.Contact) error
}

type productService interface {
	Preview(ctx context.Context, supplierID string, rows []product.Row) (*product.Preview, error)
	Import(ctx context.Context, in product.Import) (product.Summary, error)
	Match(ctx context.Context, wine product.Wine) (*product.Wine, int, error)
	Ensure(ctx context.Context, wine product.Wine) (int64, error)
}

type tastingService interface {
	Save(ctx context.Context, in tasting.Save) error
}

type llmService interface {
	Extract(ctx context.Context, request llm.Request) (*llm.Response, error)
	OCR(ctx context.Context, document llm.Document) (*llm.Response, error)
}

type usageService interface {
	Log(ctx context.Context, jobID, promptVersion string, response *llm.Response) error
	GetByJob(ctx context.Context, jobID string) (*usage.LlmUsage, error)
}

type Service struct {
	repo		repository
	contact	contactService
	product	productService
	tasting	tastingService
	llm			llmService
	usage		usageService

	// The database is the queue. The worker reads the next job from it.
	// A signal here only wakes the worker up. See worker.go.
	wake		chan struct{}
}

func NewService(r repository, cs contactService, ps productService, ts tastingService, ls llmService, us usageService) *Service {
	return &Service{
		repo: r,
		contact: cs,
		product: ps,
		tasting: ts,
		llm: ls,
		usage: us,
		wake: make(chan struct{}, 1),
	}
}

func (s *Service) GetJob(ctx context.Context, id string) (Job, error) {
	if ctx.Err() != nil {
		return Job{}, ctx.Err()
	}

	return s.repo.GetJob(ctx, id)
}

// Returns one page of jobs, newest first, and the id to pass as before for the next page.
// An empty status returns every status. An empty before returns the first page.
// The next id is empty on the last page.
func (s *Service) GetPage(ctx context.Context, status, before string) ([]Job, string, error) {
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}

	// One job more than the page tells if there is a next page.
	jobs, err := s.repo.GetJobsPage(ctx, GetJobsPageParams{
		Status: status,
		Before: before,
		Size: pageSize + 1,
	})
	if err != nil {
		return nil, "", err
	}

	if len(jobs) <= pageSize {
		return jobs, "", nil
	}

	jobs = jobs[:pageSize]

	return jobs, jobs[pageSize - 1].ID, nil
}

// Returns the newest jobs, at most size.
func (s *Service) GetRecentJobs(ctx context.Context, size int) ([]Job, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	return s.repo.GetRecentJobs(ctx, int64(size))
}

func (s *Service) CountJobs(ctx context.Context, status string) (int, error) {
	count, err := s.repo.CountJobsByStatus(ctx, status)
	return int(count), err
}

// Returns the number of jobs that were created since midnight.
func (s *Service) CountJobsToday(ctx context.Context) (int, error) {
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	count, err := s.repo.CountJobsSince(ctx, midnight.Unix())
	return int(count), err
}

// Returns the job, its files, the visit and the model usage.
// The files come without their data. The images are read one at a time, see GetFile.
// A visit in review also gets the preview of each price list.
func (s *Service) GetDetail(ctx context.Context, id string) (*Detail, error) {
	job, err := s.GetJob(ctx, id)
	if err != nil {
		return nil, err
	}

	files, err := s.repo.GetJobFileInfos(ctx, id)
	if err != nil {
		return nil, err
	}

	usage, err := s.usage.GetByJob(ctx, id)
	if err != nil {
		return nil, err
	}

	detail := Detail{Job: job, Files: files, Usage: usage}

	if job.Duplicate != "" {
		if err := json.Unmarshal([]byte(job.Duplicate), &detail.Duplicate); err != nil {
			return nil, err
		}
	}

	// A waiting job has no result yet, or it is a rework. The page only polls.
	if job.IsWaiting() {
		return &detail, nil
	}

	// A failed job without a result gets an empty visit, so the user can enter the supplier by hand.
	visit := job.Visit()
	detail.Visit = &visit

	// A completed visit shows the summary of its import. A preview now would show every row as unchanged.
	if job.Status == StatusCompleted {
		return &detail, nil
	}

	var supplierID string
	if detail.Duplicate != nil {
		supplierID = detail.Duplicate.ID
	}

	if err := s.Preview(ctx, &detail, supplierID); err != nil {
		return nil, err
	}

	return &detail, nil
}

// Applies the mapping of each price list of the visit to every row, and fills the previews.
// The supplier id is the contact that the user merges into, or empty for a new supplier.
// A mapping that the user can fix goes to the MappingError of its list, not to the error.
func (s *Service) Preview(ctx context.Context, detail *Detail, supplierID string) error {
	detail.Lists = nil

	for _, list := range detail.Visit.PriceLists {
		file, err := s.repo.GetJobFile(ctx, GetJobFileParams{JobID: detail.Job.ID, ID: list.FileID})
		if err != nil {
			return err
		}

		item := ListDetail{Name: file.Name}

		if item.Table, err = tableOf(file); err != nil {
			item.MappingError = err.Error()
			detail.Lists = append(detail.Lists, item)
			continue
		}

		rows, skipped, err := product.Apply(item.Table, product.CleanMapping(item.Table.Headers, list.Mapping))
		if err != nil {
			item.MappingError = err.Error()
			detail.Lists = append(detail.Lists, item)
			continue
		}

		if item.Preview, err = s.product.Preview(ctx, supplierID, rows); err != nil {
			return err
		}
		item.Preview.Summary.Skipped = skipped

		detail.Lists = append(detail.Lists, item)
	}

	return nil
}

// Saves the visit as one new job and wakes the worker up.
// The job and its files are saved in one transaction, so the worker never reads a job without its files.
// The order of the files is the order that the worker sends them in:
// the cards, the price lists, the bottles, then the notes.
func (s *Service) Create(ctx context.Context, capture Capture) (Job, error) {
	uploads := slices.Concat(capture.Cards, capture.PriceLists, capture.Bottles, capture.Notes)
	if len(uploads) == 0 {
		return Job{}, ErrEmptyVisit
	}

	// The inbox names the job after its first file until the visit is read.
	first := uploads[0]

	var job Job
	err := s.repo.InTx(ctx, func(repo Querier) error {
		var err error
		job, err = repo.CreateJob(ctx, CreateJobParams{
			ID: uuid.NewV7().String(),
			Kind: KindVisit,
			FileName: first.Name,
			FileType: fileType(first),
			Context: capture.Context,
			SourceHash: sourceHash(capture.Context, uploads),
		})
		if err != nil {
			return err
		}

		for _, group := range []struct{ role string; files []Upload }{
			{RoleCard, capture.Cards},
			{RolePriceList, capture.PriceLists},
			{RoleBottle, capture.Bottles},
			{RoleNotes, capture.Notes},
		} {
			for _, file := range group.files {
				if err := repo.CreateJobFile(ctx, newJobFile(job.ID, group.role, file)); err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		return Job{}, err
	}

	s.notify()

	return job, nil
}

// Saves the reviewed visit, in the order that each step needs:
//
//  1. The supplier goes to the address book. An empty mergeInto creates a new contact.
//  2. Each price list imports its offers with the supplier.
//  3. Each kept tasting is linked to its wine. A wine that is not in the catalogue yet is added,
//     so a tasted wine from the price list of step 2 is found by its name key.
//
// The price lists are checked before the address book is changed, so a wrong mapping changes nothing.
func (s *Service) Save(ctx context.Context, id string, visit Visit, mergeInto string) (Job, error) {
	job, err := s.GetJob(ctx, id)
	if err != nil {
		return Job{}, err
	}

	if job.Status != StatusReview && job.Status != StatusFailed {
		return Job{}, ErrNotEditable
	}

	rows := make([][]product.Row, len(visit.PriceLists))
	for i := range visit.PriceLists {
		list := &visit.PriceLists[i]

		table, err := s.readTable(ctx, id, list.FileID)
		if err != nil {
			return Job{}, err
		}

		list.Mapping = product.CleanMapping(table.Headers, list.Mapping)
		if rows[i], _, err = product.Apply(table, list.Mapping); err != nil {
			return Job{}, err
		}
	}

	if len(visit.PriceLists) > 0 && !visit.HasSupplier() {
		return Job{}, ErrMissingSupplier
	}

	supplierID := mergeInto
	if visit.HasSupplier() {
		if mergeInto == "" {
			supplierID, err = s.contact.Create(ctx, visit.Supplier)
		} else {
			err = s.contact.Merge(ctx, mergeInto, visit.Supplier)
		}
		if err != nil {
			return Job{}, err
		}
	}

	for i := range visit.PriceLists {
		list := &visit.PriceLists[i]

		summary, err := s.product.Import(ctx, product.Import{
			SupplierID: supplierID,
			SupplierName: cmp.Or(visit.Supplier.Company, visit.Supplier.Name()),
			Currency: list.Mapping.Currency,
			JobID: id,
			Rows: rows[i],
		})
		if err != nil {
			return Job{}, err
		}
		list.Summary = &summary
	}

	if err := s.saveTastings(ctx, id, visit); err != nil {
		return Job{}, err
	}

	visit.Note = ""
	result, err := json.Marshal(visit)
	if err != nil {
		return Job{}, err
	}

	if err := s.repo.CompleteJob(ctx, CompleteJobParams{
		ID: id,
		Result: string(result),
		ResultID: supplierID,
	}); err != nil {
		return Job{}, err
	}

	return s.GetJob(ctx, id)
}

// Links each kept tasting to a wine of the catalogue and saves it.
// The chosen match is the wine, else the wine of the entry. Ensure finds the wine by its name key,
// or adds it. The first bottle photo is copied to the tasting, because the job files are deleted later.
func (s *Service) saveTastings(ctx context.Context, id string, visit Visit) error {
	kept := visit.Kept()
	if len(kept) == 0 {
		return nil
	}

	save := tasting.Save{JobID: id, TastedOn: visit.TastedOn}

	for _, entry := range kept {
		wine := entry.Wine
		if entry.UseMatch && entry.Match != nil {
			wine = entry.Match.Wine
		}

		if wine.Producer == "" && wine.Name == "" {
			return tasting.ErrMissingWine
		}

		wineID, err := s.product.Ensure(ctx, productWine(wine))
		if err != nil {
			return err
		}

		saved := tasting.SaveEntry{Entry: entry, WineID: wineID}

		if len(entry.Bottles) > 0 {
			file, err := s.GetFile(ctx, id, entry.Bottles[0])
			if err != nil {
				return err
			}
			saved.Image, saved.ImageType = file.Data, file.MimeType
		}

		save.Entries = append(save.Entries, saved)
	}

	return s.tasting.Save(ctx, save)
}

// Puts a reviewed visit in the queue again, with the corrections and a note for the model.
// The corrections of the user become the result, so the model starts from them.
// Only the price lists go to the model again. The supplier and the tastings stay as the user left them.
// The files and their OCR text stay, so a rework is one small model request per price list.
// The duplicate is cleared, because the worker looks up the supplier again.
func (s *Service) Rework(ctx context.Context, id string, visit Visit) error {
	visit.Note = strings.TrimSpace(visit.Note)
	if visit.Note == "" {
		return ErrMissingNote
	}

	if len(visit.PriceLists) == 0 {
		return ErrMissingFile
	}

	job, err := s.GetJob(ctx, id)
	if err != nil {
		return err
	}

	if job.Status != StatusReview && job.Status != StatusFailed {
		return ErrNotEditable
	}

	result, err := json.Marshal(visit)
	if err != nil {
		return err
	}

	if err := s.repo.QueueRework(ctx, QueueReworkParams{
		ID: id,
		Result: string(result),
	}); err != nil {
		return err
	}

	s.notify()

	return nil
}

// Puts the job in the queue again. The old result stays until the new one is ready.
func (s *Service) Retry(ctx context.Context, id string) error {
	job, err := s.GetJob(ctx, id)
	if err != nil {
		return err
	}

	if job.Status == StatusCompleted || job.IsWaiting() {
		return ErrNotEditable
	}

	if err := s.repo.UpdateJobStatus(ctx, UpdateJobStatusParams{
		ID: id,
		Status: StatusQueued,
	}); err != nil {
		return err
	}

	s.notify()

	return nil
}

// Deletes the job and its files. The usage rows stay.
func (s *Service) Discard(ctx context.Context, id string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}

	return s.repo.DeleteJob(ctx, id)
}

// Returns one image file of the job, for example a business card or a bottle photo.
func (s *Service) GetFile(ctx context.Context, id string, fileID int64) (*JobFile, error) {
	file, err := s.repo.GetJobFile(ctx, GetJobFileParams{JobID: id, ID: fileID})
	if errors.Is(err, sql.ErrNoRows) || err == nil && !strings.HasPrefix(file.MimeType, "image/") {
		return nil, ErrMissingImage
	}
	if err != nil {
		return nil, err
	}

	return &file, nil
}

// Reads the table of one price list of a job.
// A PDF or an image is read from its OCR text, which the worker stored.
func (s *Service) readTable(ctx context.Context, id string, fileID int64) (*document.Table, error) {
	file, err := s.repo.GetJobFile(ctx, GetJobFileParams{JobID: id, ID: fileID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMissingFile
	}
	if err != nil {
		return nil, err
	}

	return tableOf(file)
}

func tableOf(file JobFile) (*document.Table, error) {
	if needsOCR(file) {
		if file.Text == "" {
			return nil, ErrEmptyDocument
		}

		return document.FromMarkdown(file.Text)
	}

	return document.Read(file.Name, file.Data)
}

func productWine(wine tasting.Wine) product.Wine {
	return product.Wine{
		Producer: wine.Producer,
		Name: wine.Name,
		Vintage: int64(wine.Vintage),
		VolumeMl: int64(wine.VolumeMl),
	}
}

// The icon of the job in the inbox.
func fileType(upload Upload) string {
	switch {
	case isImage(upload):
		return "image"
	case isPdf(upload):
		return "pdf"
	case path.Ext(upload.Name) != "":
		return "sheet"
	}

	return "doc"
}

func newJobFile(jobID, role string, upload Upload) CreateJobFileParams {
	return CreateJobFileParams{
		JobID: jobID,
		Role: role,
		Name: upload.Name,
		MimeType: upload.MimeType,
		Data: upload.Data,
	}
}

// A hash of everything that is sent to the model,
// so two extractions of the same input can be compared.
func sourceHash(userContext string, uploads []Upload) string {
	hash := sha256.New()
	hash.Write([]byte(userContext))

	for _, upload := range uploads {
		hash.Write(upload.Data)
	}

	return hex.EncodeToString(hash.Sum(nil))
}
