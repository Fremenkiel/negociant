package job

import (
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/tasting"
)

// The largest visit that the server accepts: every card, price list, note and bottle photo.
const maxUploadSize = 40 << 20

// The part of an upload that is kept in memory. The rest goes to a temporary file.
const maxUploadMemory = 8 << 20

// Reads the capture form of a visit.
// The second value has one message per field that is not valid. It is empty when the form is valid.
func readCapture(w http.ResponseWriter, r *http.Request) (Capture, map[string]string) {
	errs := map[string]string{}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(maxUploadMemory); err != nil {
		errs["form"] = "The upload is not valid or larger than 40 MB."
		return Capture{}, errs
	}
	// The files are read into the capture below, so the temporary files can go.
	defer r.MultipartForm.RemoveAll()

	capture := Capture{Context: strings.TrimSpace(r.FormValue("context"))}

	capture.Cards = readField(r, "cards", errs, func(file Upload) string {
		if !isImage(file) {
			return fmt.Sprintf("%s is not a JPEG, PNG, GIF or WebP image.", file.Name)
		}
		return ""
	})

	capture.PriceLists = readField(r, "price_lists", errs, func(file Upload) string {
		switch {
		case strings.EqualFold(path.Ext(file.Name), ".xls"):
			return fmt.Sprintf("%s is an old Excel file. Save it as XLSX and upload it again.", file.Name)
		case !isSheet(file) && !isPdf(file) && !isImage(file):
			return fmt.Sprintf("%s is not a PDF, XLSX, CSV or image.", file.Name)
		}
		return ""
	})

	capture.Notes = readField(r, "notes", errs, func(file Upload) string {
		if !isImage(file) && !isText(file) && !isPdf(file) {
			return fmt.Sprintf("%s is not a photo, a PDF or a text file.", file.Name)
		}
		return ""
	})

	capture.Bottles = readField(r, "bottles", errs, func(file Upload) string {
		if !isImage(file) {
			return fmt.Sprintf("%s is not a JPEG, PNG, GIF or WebP image.", file.Name)
		}
		return ""
	})

	if len(errs) == 0 && len(capture.Cards) + len(capture.PriceLists) + len(capture.Notes) + len(capture.Bottles) == 0 {
		errs["form"] = "Add a business card, a price list, tasting notes or a bottle photo."
	}

	return capture, errs
}

// Reads the files of one field. The check returns a message for a file that is not valid.
func readField(r *http.Request, field string, errs map[string]string, check func(Upload) string) []Upload {
	files, err := readFiles(r, field)
	if err != nil {
		errs[field] = "The files could not be read. Try again."
		return nil
	}

	for _, file := range files {
		if message := check(file); message != "" {
			errs[field] = message
		}
	}

	return files
}

// Reads the review form of a visit over the stored result.
// The supplier has the fields of a contact. Each price list has its fields with the prefix "p<index>.",
// and each tasting with the prefix "t<index>.". What is not in the form stays as stored:
// the file of each price list, and the heading, the bottles and the match of each tasting.
// The second value is the id of the contact to merge into, or empty to create a new contact.
func readVisit(r *http.Request, stored Visit) (Visit, string, map[string]string) {
	errs := map[string]string{}

	if err := r.ParseForm(); err != nil {
		errs["form"] = "The form is not valid."
		return stored, "", errs
	}

	visit := Visit{Note: strings.TrimSpace(r.PostFormValue("note"))}

	var mergeInto string
	visit.Supplier, mergeInto = readContact(r, errs)

	for i, list := range stored.PriceLists {
		list.Mapping = readMapping(r, "p" + strconv.Itoa(i) + ".", errs)
		visit.PriceLists = append(visit.PriceLists, list)
	}

	if len(visit.PriceLists) > 0 && !visit.HasSupplier() {
		errs["form"] = "Add the name, the company or the email of the supplier of the price list."
	}

	visit.TastedOn = strings.TrimSpace(r.PostFormValue("tasted_on"))
	for i, entry := range stored.Entries {
		visit.Entries = append(visit.Entries, readEntry(r, "t" + strconv.Itoa(i) + ".", entry, errs))
	}

	if len(visit.Kept()) > 0 {
		if _, err := time.Parse(time.DateOnly, visit.TastedOn); err != nil {
			errs["tasted_on"] = "Enter the date of the tasting."
		}
	}

	if !visit.HasSupplier() && len(visit.Kept()) == 0 {
		errs["form"] = "Keep a supplier or a tasting, or discard the visit."
	}

	return visit, mergeInto, errs
}

// Reads the supplier fields. The second value is the contact to merge into, or empty.
func readContact(r *http.Request, errs map[string]string) (contact.Contact, string) {
	c := contact.Contact{
		FirstName: r.PostFormValue("first_name"),
		LastName: r.PostFormValue("last_name"),
		Company: r.PostFormValue("company"),
		JobTitle: r.PostFormValue("job_title"),
		Emails: r.PostForm["emails"],
		PhoneNumbers: r.PostForm["phone_numbers"],
		Website: r.PostFormValue("website"),
		Address: r.PostFormValue("address"),
		Notes: r.PostFormValue("notes"),
	}
	c.Normalize()

	for _, email := range c.Emails {
		if _, err := mail.ParseAddress(email); err != nil {
			errs["emails"] = fmt.Sprintf("%s is not a valid email address.", email)
		}
	}

	mergeInto := r.PostFormValue("merge_into")
	if mergeInto != "" && !strings.HasPrefix(mergeInto, "people/") {
		errs["form"] = "The contact to merge into is not valid."
	}

	return c, mergeInto
}

// Reads the price settings and the mapping of one price list.
// The mapping has one "<prefix>map.<column>" field per column.
func readMapping(r *http.Request, prefix string, errs map[string]string) product.Mapping {
	mapping := product.Mapping{
		Fields: map[string]string{},
		Currency: strings.ToUpper(strings.TrimSpace(r.PostFormValue(prefix + "currency"))),
		PriceBasis: r.PostFormValue(prefix + "price_basis"),
		TaxIncluded: r.PostFormValue(prefix + "tax_included") == "true",
	}

	for name, values := range r.PostForm {
		if column, ok := strings.CutPrefix(name, prefix + "map."); ok && len(values) > 0 {
			if !slices.Contains(product.Fields, values[0]) {
				errs[prefix + "mapping"] = fmt.Sprintf("%s is not a catalogue field.", values[0])
			}
			mapping.Fields[column] = values[0]
		}
	}

	if len(mapping.Currency) != 3 {
		errs[prefix + "currency"] = "Enter the currency of the prices as a code of 3 letters, for example EUR."
	}

	if mapping.PriceBasis != product.BasisBottle && mapping.PriceBasis != product.BasisCase {
		errs[prefix + "price_basis"] = "Choose if the prices are per bottle or per case."
	}

	if vat := strings.TrimSpace(r.PostFormValue(prefix + "vat_percent")); vat != "" {
		percent, err := strconv.ParseFloat(strings.ReplaceAll(vat, ",", "."), 64)
		if err != nil || percent < 0 || percent >= 100 {
			errs[prefix + "vat_percent"] = "Enter the VAT rate in percent, for example 20, or leave it empty."
		}
		mapping.VatPercent = percent
	}

	return mapping
}

// Reads one tasted wine over the stored entry.
func readEntry(r *http.Request, prefix string, entry tasting.Entry, errs map[string]string) tasting.Entry {
	value := func(name string) string {
		return strings.TrimSpace(r.PostFormValue(prefix + name))
	}

	entry.Skip = value("skip") == "true"
	entry.Wine.Producer = value("producer")
	entry.Wine.Name = value("name")
	entry.Thoughts = value("thoughts")
	entry.UseMatch = entry.Match != nil && value("use_match") == "true"

	entry.Notes = tasting.Notes{}
	for _, field := range tasting.Fields {
		entry.Notes[field.Key] = value(field.Key)
	}
	entry.Notes = entry.Notes.Clean()

	var message string
	if entry.Wine.Vintage, message = parseVintage(value("vintage")); message != "" {
		errs[prefix + "vintage"] = message
	}

	if volume, err := strconv.Atoi(value("volume_ml")); err == nil && volume > 0 {
		entry.Wine.VolumeMl = volume
	} else {
		errs[prefix + "volume_ml"] = "Enter the size of the bottle in ml, for example 750."
	}

	if entry.Score, message = tasting.ParseScore(value("score")); message != "" {
		errs[prefix + "score"] = message
	}

	if !entry.Skip && entry.Wine.Producer == "" && entry.Wine.Name == "" {
		errs[prefix + "name"] = "Enter the producer or the name of the wine."
	}

	return entry
}

// An empty vintage or "NV" is a non-vintage wine.
func parseVintage(value string) (int, string) {
	if value == "" || strings.EqualFold(value, "NV") {
		return 0, ""
	}

	vintage, err := strconv.Atoi(value)
	if err != nil || vintage < 1800 || vintage > time.Now().Year() {
		return 0, "Enter the year of the harvest, or NV."
	}

	return vintage, ""
}

// Reads every file of a form field. A field without a file gives an empty list.
func readFiles(r *http.Request, field string) ([]Upload, error) {
	var uploads []Upload

	for _, header := range r.MultipartForm.File[field] {
		if header.Filename == "" || header.Size == 0 {
			continue
		}

		file, err := header.Open()
		if err != nil {
			return nil, err
		}

		data, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			return nil, err
		}

		// Read the type from the bytes. The type that the browser sends can be wrong.
		uploads = append(uploads, Upload{
			Name: header.Filename,
			MimeType: http.DetectContentType(data),
			Data: data,
		})
	}

	return uploads, nil
}

// Only the image types that the model reads.
func isImage(upload Upload) bool {
	switch upload.MimeType {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	}

	return false
}

func isText(upload Upload) bool {
	return strings.HasPrefix(upload.MimeType, "text/plain")
}

// A CSV or an XLSX file. The type from the bytes is "text/plain" or "application/zip",
// so the name tells the two apart from other text and zip files.
func isSheet(upload Upload) bool {
	switch strings.ToLower(path.Ext(upload.Name)) {
	case ".csv":
		return isText(upload)
	case ".xlsx":
		return upload.MimeType == "application/zip"
	}

	return false
}

// A digital or a scanned PDF. The worker reads both with OCR.
func isPdf(upload Upload) bool {
	return upload.MimeType == mimePdf
}
