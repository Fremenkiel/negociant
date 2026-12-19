package job

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/testutil"
	"github.com/fremenkiel/negociant/internal/usage"
)

// The start of a PNG file, so the bytes are detected as an image.
var testImage = []byte("\x89PNG\r\n\x1a\n0000")

const testContent = `{
	"first_name": "Ada",
	"last_name": "Lovelace",
	"company": "Domaine Lovelace",
	"job_title": null,
	"emails": ["ADA@domaine.fr"],
	"phone_numbers": [],
	"website": null,
	"address": null,
	"notes": null
}`

func TestServiceCreate(t *testing.T) {
	tests := []struct{
		name					string
		capture				Capture
		expectedRoles	[]string
		expectedName	string
		expectedError	error
	} {
		{
			name: "visit",
			capture: Capture{
				Context: "Tasting in Meursault.",
				Notes: []Upload{{Name: "notes.txt", MimeType: "text/plain; charset=utf-8", Data: []byte("Tessons")}},
				Bottles: []Upload{{Name: "bottle.png", MimeType: "image/png", Data: testImage}},
				PriceLists: []Upload{{Name: "tarif.csv", MimeType: "text/plain; charset=utf-8", Data: []byte(testPriceList)}},
				Cards: []Upload{{Name: "card.png", MimeType: "image/png", Data: testImage}},
			},
			expectedRoles: []string{RoleCard, RolePriceList, RoleBottle, RoleNotes},
			expectedName: "card.png",
		},
		{
			name: "notes_only",
			capture: Capture{
				Notes: []Upload{{Name: "notes.txt", MimeType: "text/plain; charset=utf-8", Data: []byte("Tessons")}},
			},
			expectedRoles: []string{RoleNotes},
			expectedName: "notes.txt",
		},
		{
			name: "empty",
			capture: Capture{Context: "Nothing uploaded."},
			expectedError: ErrEmptyVisit,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := newTestService(t, &mockLlm{content: testContent}, &mockContacts{})

			job, err := service.Create(t.Context(), test.capture)
			if !errors.Is(err, test.expectedError) {
				t.Fatalf("unexpected err, %v got %v", test.expectedError, err)
			}

			if test.expectedError != nil {
				return
			}

			if job.Kind != KindVisit || job.Status != StatusQueued || job.FileName != test.expectedName || job.SourceHash == "" {
				t.Fatalf("unexpected job, %v", job)
			}

			detail, err := service.GetDetail(t.Context(), job.ID)
			if err != nil {
				t.Fatalf("unexpected err, %v", err)
			}

			var roles []string
			for _, file := range detail.Files {
				roles = append(roles, file.Role)
			}

			if strings.Join(roles, ",") != strings.Join(test.expectedRoles, ",") {
				t.Fatalf("unexpected files, %v got %v", test.expectedRoles, roles)
			}

			if len(service.wake) != 1 {
				t.Fatalf("unexpected wake signal, 1 got %d", len(service.wake))
			}
		})
	}
}

// A visit with only a business card reads the supplier and looks it up in the address book.
func TestServiceProcess(t *testing.T) {
	tests := []struct{
		name							string
		llm								*mockLlm
		contacts					*mockContacts
		expectedStatus		string
		expectedEmail			string
		expectedDuplicate	bool
		expectedUsage			int
	} {
		{
			name: "review",
			llm: &mockLlm{content: testContent},
			contacts: &mockContacts{},
			expectedStatus: StatusReview,
			expectedEmail: "ada@domaine.fr",
			expectedDuplicate: false,
			expectedUsage: 1,
		},
		{
			name: "duplicate",
			llm: &mockLlm{content: testContent},
			contacts: &mockContacts{duplicate: &contact.Duplicate{ID: "people/c1", Reason: contact.ReasonEmail}},
			expectedStatus: StatusReview,
			expectedEmail: "ada@domaine.fr",
			expectedDuplicate: true,
			expectedUsage: 1,
		},
		{
			name: "model_error",
			llm: &mockLlm{err: llm.ErrRequestFailed},
			contacts: &mockContacts{},
			expectedStatus: StatusFailed,
			expectedUsage: 0,
		},
		{
			name: "invalid_json",
			llm: &mockLlm{content: "not json"},
			contacts: &mockContacts{},
			expectedStatus: StatusFailed,
			expectedUsage: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := newTestService(t, test.llm, test.contacts)
			usage := service.usage.(*mockUsage)

			job := createTestJob(t, service)
			service.run(t.Context(), job.ID)

			detail, err := service.GetDetail(t.Context(), job.ID)
			if err != nil {
				t.Fatalf("unexpected err, %v", err)
			}

			if detail.Job.Status != test.expectedStatus {
				t.Fatalf("unexpected status, %s got %s (%s)", test.expectedStatus, detail.Job.Status, detail.Job.Error)
			}

			if test.expectedStatus == StatusFailed && (detail.Job.Error == "" || detail.Visit == nil) {
				t.Fatalf("unexpected failed job, an error and an empty visit got %q and %v", detail.Job.Error, detail.Visit)
			}

			if test.expectedEmail != "" && detail.Visit.Supplier.Email() != test.expectedEmail {
				t.Fatalf("unexpected email, %s got %s", test.expectedEmail, detail.Visit.Supplier.Email())
			}

			if (detail.Duplicate != nil) != test.expectedDuplicate {
				t.Fatalf("unexpected duplicate, %v got %v", test.expectedDuplicate, detail.Duplicate)
			}

			if usage.count != test.expectedUsage {
				t.Fatalf("unexpected usage count, %d got %d", test.expectedUsage, usage.count)
			}
		})
	}
}

// The worker processes every waiting job, oldest first, and then stops.
// The first photo of the card is the front, the second the back.
func TestServiceDrain(t *testing.T) {
	model := &mockLlm{content: testContent}
	service := newTestService(t, model, &mockContacts{})

	first, err := service.Create(t.Context(), Capture{
		Cards: []Upload{
			{Name: "card.png", MimeType: "image/png", Data: testImage},
			{Name: "back.png", MimeType: "image/png", Data: testImage},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	second := createTestJob(t, service)

	service.drain(t.Context())

	for _, id := range []string{first.ID, second.ID} {
		job, err := service.GetJob(t.Context(), id)
		if err != nil || job.Status != StatusReview {
			t.Fatalf("unexpected status, %s got %s (%v)", StatusReview, job.Status, err)
		}
	}

	if len(model.requests) != 2 {
		t.Fatalf("unexpected request count, 2 got %d", len(model.requests))
	}

	request := model.requests[0]
	expectedImages := "<images>\n1. front of the business card\n2. back of the business card\n</images>"
	if len(request.Images) != 2 || !strings.Contains(request.Text, expectedImages) {
		t.Fatalf("unexpected request, 2 images and %q got %d images and %q", expectedImages, len(request.Images), request.Text)
	}
}

// The pages follow each other without a gap or a repeat, and the last page has no next id.
func TestServiceGetPage(t *testing.T) {
	service := newTestService(t, &mockLlm{content: testContent}, &mockContacts{})

	for range pageSize + 3 {
		createTestJob(t, service)
	}

	tests := []struct{
		name,
		status				string
		pages					int
		expectedTotal	int
	} {
		{name: "all", status: "", pages: 2, expectedTotal: pageSize + 3},
		{name: "queued", status: StatusQueued, pages: 2, expectedTotal: pageSize + 3},
		{name: "failed", status: StatusFailed, pages: 1, expectedTotal: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			seen := map[string]bool{}
			var before string
			var pages int

			for {
				jobs, next, err := service.GetPage(t.Context(), test.status, before)
				if err != nil {
					t.Fatalf("unexpected err, %v", err)
				}
				pages++

				for _, job := range jobs {
					if seen[job.ID] {
						t.Fatalf("unexpected repeated job, %s", job.ID)
					}
					seen[job.ID] = true
				}

				if next == "" {
					break
				}
				before = next
			}

			if pages != test.pages || len(seen) != test.expectedTotal {
				t.Fatalf("unexpected pages, %d pages of %d jobs got %d pages of %d jobs", test.pages, test.expectedTotal, pages, len(seen))
			}
		})
	}
}

// A visit with only a card saves the supplier to the address book.
func TestServiceSave(t *testing.T) {
	tests := []struct{
		name							string
		mergeInto					string
		expectedResultID	string
		expectedCreated,
		expectedMerged		int
	} {
		{
			name: "create",
			mergeInto: "",
			expectedResultID: "people/new",
			expectedCreated: 1,
			expectedMerged: 0,
		},
		{
			name: "merge",
			mergeInto: "people/c1",
			expectedResultID: "people/c1",
			expectedCreated: 0,
			expectedMerged: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			contacts := &mockContacts{}
			service := newTestService(t, &mockLlm{content: testContent}, contacts)

			job := createTestJob(t, service)
			service.run(t.Context(), job.ID)

			visit := Visit{Supplier: contact.Contact{FirstName: "Ada"}}

			saved, err := service.Save(t.Context(), job.ID, visit, test.mergeInto)
			if err != nil {
				t.Fatalf("unexpected err, %v", err)
			}

			if saved.Status != StatusCompleted || saved.ResultID != test.expectedResultID {
				t.Fatalf("unexpected job, %s %s got %s %s", StatusCompleted, test.expectedResultID, saved.Status, saved.ResultID)
			}

			if contacts.created != test.expectedCreated || contacts.merged != test.expectedMerged {
				t.Fatalf("unexpected calls, %d/%d got %d/%d", test.expectedCreated, test.expectedMerged, contacts.created, contacts.merged)
			}

			if url := resultURL(&saved); url != contactURL(test.expectedResultID) {
				t.Fatalf("unexpected result url, %s got %s", contactURL(test.expectedResultID), url)
			}

			if _, err := service.Save(t.Context(), job.ID, visit, ""); !errors.Is(err, ErrNotEditable) {
				t.Fatalf("unexpected err on a second save, %v got %v", ErrNotEditable, err)
			}
		})
	}
}

// A PDF is read with OCR once. A retry reads the stored text and does not pay again.
func TestServiceReadText(t *testing.T) {
	tests := []struct{
		name							string
		llm								*mockLlm
		runs							int
		expectedStatus		string
		expectedOcr,
		expectedUsage			int
		expectedDocument	string
	} {
		{
			name: "pdf",
			llm: &mockLlm{content: testTastings, ocrText: "Roulot Tessons 20, acidity high"},
			runs: 1,
			expectedStatus: StatusReview,
			expectedOcr: 1,
			expectedUsage: 2,
			expectedDocument: "<document name=\"notes.pdf\">\nRoulot Tessons 20, acidity high\n</document>",
		},
		{
			name: "retry",
			llm: &mockLlm{content: testTastings, ocrText: "Roulot Tessons 20, acidity high"},
			runs: 2,
			expectedStatus: StatusReview,
			expectedOcr: 1,
			expectedUsage: 3,
			expectedDocument: "Roulot Tessons 20, acidity high",
		},
		{
			name: "empty_pdf",
			llm: &mockLlm{content: testTastings, ocrText: " "},
			runs: 1,
			expectedStatus: StatusFailed,
			expectedOcr: 1,
			expectedUsage: 1,
		},
		{
			name: "ocr_error",
			llm: &mockLlm{content: testTastings, ocrErr: llm.ErrRequestFailed},
			runs: 1,
			expectedStatus: StatusFailed,
			expectedOcr: 1,
			expectedUsage: 0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := newTestService(t, test.llm, &mockContacts{})
			usage := service.usage.(*mockUsage)

			job, err := service.Create(t.Context(), Capture{
				Notes: []Upload{{Name: "notes.pdf", MimeType: mimePdf, Data: []byte("%PDF-1.7")}},
			})
			if err != nil {
				t.Fatal(err)
			}

			for range test.runs {
				if err := service.repo.UpdateJobStatus(t.Context(), UpdateJobStatusParams{ID: job.ID, Status: StatusQueued}); err != nil {
					t.Fatal(err)
				}
				service.run(t.Context(), job.ID)
			}

			saved, err := service.GetJob(t.Context(), job.ID)
			if err != nil {
				t.Fatal(err)
			}

			if saved.Status != test.expectedStatus {
				t.Fatalf("unexpected status, %s got %s (%s)", test.expectedStatus, saved.Status, saved.Error)
			}

			if test.llm.ocrCount != test.expectedOcr {
				t.Fatalf("unexpected OCR count, %d got %d", test.expectedOcr, test.llm.ocrCount)
			}

			if usage.count != test.expectedUsage {
				t.Fatalf("unexpected usage count, %d got %d", test.expectedUsage, usage.count)
			}

			if test.expectedDocument == "" {
				return
			}

			for _, request := range test.llm.requests {
				if !strings.Contains(request.Text, test.expectedDocument) {
					t.Fatalf("unexpected request text, %q not in %q", test.expectedDocument, request.Text)
				}
			}
		})
	}
}

// Only a job that was completed more than 3 days ago is deleted, with its files.
func TestServiceDeleteExpired(t *testing.T) {
	now := time.Now()

	tests := []struct{
		name						string
		status					string
		completedAt			time.Time
		expectedDeleted	bool
	} {
		{name: "completed_old", status: StatusCompleted, completedAt: now.Add(-retention - time.Minute), expectedDeleted: true},
		{name: "completed_new", status: StatusCompleted, completedAt: now.Add(-retention + time.Minute), expectedDeleted: false},
		{name: "queued", status: StatusQueued, completedAt: now.Add(-30 * 24 * time.Hour), expectedDeleted: false},
		{name: "processing", status: StatusProcessing, completedAt: now.Add(-30 * 24 * time.Hour), expectedDeleted: false},
		{name: "review", status: StatusReview, completedAt: now.Add(-30 * 24 * time.Hour), expectedDeleted: false},
		{name: "failed", status: StatusFailed, completedAt: now.Add(-30 * 24 * time.Hour), expectedDeleted: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			database := testutil.NewDatabase(t)
			service := NewService(NewRepository(database), &mockContacts{}, newProductService(database), newTastingService(database), &mockLlm{content: testContent}, &mockUsage{})

			job := createTestJob(t, service)

			if _, err := database.Exec(
				"UPDATE jobs SET status = ?, completed_at = ? WHERE id = ?",
				test.status,
				test.completedAt.Unix(),
				job.ID,
				); err != nil {
				t.Fatal(err)
			}

			service.deleteExpired(t.Context(), now)

			_, err := service.GetJob(t.Context(), job.ID)
			if deleted := errors.Is(err, sql.ErrNoRows); deleted != test.expectedDeleted {
				t.Fatalf("unexpected deleted, %v got %v (%v)", test.expectedDeleted, deleted, err)
			}

			files, err := service.repo.GetJobFiles(t.Context(), job.ID)
			if err != nil {
				t.Fatal(err)
			}

			if (len(files) == 0) != test.expectedDeleted {
				t.Fatalf("unexpected file count, deleted %v got %d files", test.expectedDeleted, len(files))
			}
		})
	}
}

// The save sets the completion time, so the 3 days count from the save.
func TestServiceSaveCompletedAt(t *testing.T) {
	service := newTestService(t, &mockLlm{content: testContent}, &mockContacts{})

	job := createTestJob(t, service)
	service.run(t.Context(), job.ID)

	before := time.Now().Unix()

	saved, err := service.Save(t.Context(), job.ID, Visit{Supplier: contact.Contact{FirstName: "Ada"}}, "")
	if err != nil {
		t.Fatal(err)
	}

	if saved.CompletedAt < before {
		t.Fatalf("unexpected completed_at, at least %d got %d", before, saved.CompletedAt)
	}
}

func newTestService(t *testing.T, l *mockLlm, c *mockContacts) *Service {
	database := testutil.NewDatabase(t)
	return NewService(NewRepository(database), c, newProductService(database), newTastingService(database), l, &mockUsage{})
}

func newProductService(database *sql.DB) *product.Service {
	return product.NewService(product.NewRepository(database))
}

func newTastingService(database *sql.DB) *tasting.Service {
	return tasting.NewService(tasting.NewRepository(database))
}

// Creates a visit with one business card. The test runs it, because no worker is started.
func createTestJob(t *testing.T, service *Service) Job {
	job, err := service.Create(t.Context(), Capture{
		Cards: []Upload{{Name: "card.png", MimeType: "image/png", Data: testImage}},
	})
	if err != nil {
		t.Fatal(err)
	}

	return job
}

// The model answers each request with the content of its schema name ("contact", "price_list"
// or "tasting"), or with content when contents has no answer for it.
type mockLlm struct {
	content		string
	contents	map[string]string
	err				error
	requests	[]llm.Request

	// The OCR answer. An empty text is an empty document.
	ocrText		string
	ocrErr		error
	ocrCount	int
}

func (m *mockLlm) Extract(ctx context.Context, request llm.Request) (*llm.Response, error) {
	m.requests = append(m.requests, request)

	if m.err != nil {
		return nil, m.err
	}

	content := m.content
	if answer, ok := m.contents[request.Schema.Name]; ok {
		content = answer
	}

	return &llm.Response{
		Model: "mistral-small-latest",
		Content: []byte(content),
		Usage: llm.Usage{PromptTokens: 1000, CompletionTokens: 100, TotalTokens: 1100},
	}, nil
}

func (m *mockLlm) OCR(ctx context.Context, document llm.Document) (*llm.Response, error) {
	m.ocrCount++

	if m.ocrErr != nil {
		return nil, m.ocrErr
	}

	return &llm.Response{
		Model: llm.OcrModel,
		Text: m.ocrText,
		Usage: llm.Usage{Pages: 1},
	}, nil
}

type mockContacts struct {
	duplicate	*contact.Duplicate
	created,
	merged		int
}

func (m *mockContacts) Lookup(ctx context.Context, c contact.Contact) (*contact.Duplicate, error) {
	return m.duplicate, nil
}

func (m *mockContacts) Create(ctx context.Context, c contact.Contact) (string, error) {
	m.created++
	return "people/new", nil
}

func (m *mockContacts) Merge(ctx context.Context, id string, c contact.Contact) error {
	m.merged++
	return nil
}

type mockUsage struct {
	count int
}

func (m *mockUsage) Log(ctx context.Context, jobID, promptVersion string, response *llm.Response) error {
	m.count++
	return nil
}

func (m *mockUsage) GetByJob(ctx context.Context, jobID string) (*usage.LlmUsage, error) {
	return nil, nil
}
