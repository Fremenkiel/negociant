package job

import (
	"cmp"
	"encoding/json"
	"strconv"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/document"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/usage"
)

const (
	// The only kind. A visit is everything from one tasting at a producer or a supplier.
	KindVisit	= "visit"

	StatusQueued			= "queued"
	StatusProcessing	= "processing"
	StatusReview			= "review"
	StatusCompleted		= "completed"
	StatusFailed			= "failed"

	RoleCard			= "card"
	RolePriceList	= "price_list"
	RoleNotes			= "notes"
	RoleBottle		= "bottle"

	mimePdf	= "application/pdf"
)

// A new visit: what the user sent from the capture form. Every list can be empty, but not all of them.
// Cards are the photos of the business card of the rep. PriceLists are the price lists of the supplier.
// Notes are the tasting notes, and Bottles the photos of the tasted bottles.
type Capture struct {
	Context			string
	Cards,
	PriceLists,
	Notes,
	Bottles			[]Upload
}

// One uploaded file.
type Upload struct {
	Name,
	MimeType	string
	Data			[]byte
}

// A file of a job without its data.
type FileInfo = GetJobFileInfosRow

// The result of a visit job, as the review page shows and saves it.
//
// One visit has one supplier. The business card and the price lists describe the same company,
// so the supplier is the rep from the card with the company details of the price list.
// Note is the last review note for the model. A job with a note is a rework.
// TastedOn is the day of the upload until the user changes it.
type Visit struct {
	Supplier		contact.Contact	`json:"supplier"`
	PriceLists	[]PriceList			`json:"price_lists"`
	TastedOn		string					`json:"tasted_on"`
	Entries			[]tasting.Entry	`json:"entries"`
	Note				string					`json:"note,omitempty"`
}

// One price list of a visit: the job file and how its columns map to the catalogue.
// The rows are not stored. They come again from the file and the mapping.
// The summary is set when the offers are imported.
type PriceList struct {
	FileID		int64							`json:"file_id"`
	Mapping		product.Mapping		`json:"mapping"`
	Summary		*product.Summary	`json:"summary,omitempty"`
}

// A job with everything that the review page shows.
// Duplicate is the supplier in the address book. Lists has one entry per price list of the visit.
type Detail struct {
	Job				Job
	Files			[]FileInfo
	Usage			*usage.LlmUsage
	Visit			*Visit
	Duplicate	*contact.Duplicate
	Lists			[]ListDetail
}

// One price list on the review page: its table and the preview of its import.
// MappingError is a problem of the mapping that the user can fix on the review page.
type ListDetail struct {
	Name					string
	Table					*document.Table
	Preview				*product.Preview
	MappingError	string
}

func (j *Job) IsWaiting() bool {
	return j.Status == StatusQueued || j.Status == StatusProcessing
}

// Returns the stored result. A job without a result gives an empty visit.
func (j *Job) Visit() Visit {
	var visit Visit
	json.Unmarshal([]byte(j.Result), &visit)

	return visit
}

// The name that the lists show for the job: the supplier company, or else the rep,
// or else the tasted wine or the number of wines.
// Before the job is read, it is the name of the first uploaded file.
func (j *Job) Title() string {
	visit := j.Visit()

	switch {
	case visit.Supplier.Company != "" || visit.Supplier.Name() != "":
		return cmp.Or(visit.Supplier.Company, visit.Supplier.Name())
	case len(visit.Entries) == 1:
		return cmp.Or(visit.Entries[0].Wine.Label(), visit.Entries[0].Heading, j.FileName)
	case len(visit.Entries) > 1:
		return strconv.Itoa(len(visit.Entries)) + " wines tasted"
	}

	return j.FileName
}

// True when the supplier has a name, a company or an email, so it can be saved as a contact.
func (v *Visit) HasSupplier() bool {
	s := v.Supplier
	return s.Name() != "" || s.Company != "" || len(s.Emails) > 0
}

// The tastings that the user keeps.
func (v *Visit) Kept() []tasting.Entry {
	var kept []tasting.Entry
	for _, entry := range v.Entries {
		if !entry.Skip {
			kept = append(kept, entry)
		}
	}

	return kept
}
