package job

import "errors"

var (
	ErrUnsupportedKind	= errors.New("Only visits can be processed. Discard this job and upload it again as a visit (UNSUPPORTED_KIND)")
	ErrEmptyVisit				= errors.New("A business card, a price list, a tasting note or a bottle photo is required (EMPTY_VISIT)")
	ErrMissingSupplier	= errors.New("A price list needs the name, the company or the email of its supplier (MISSING_SUPPLIER)")
	ErrMissingFile			= errors.New("A price list file is required (MISSING_FILE)")
	ErrMissingNote			= errors.New("Write what the model must change (MISSING_NOTE)")
	ErrMissingImage			= errors.New("The image does not exist (MISSING_IMAGE)")
	ErrNotEditable			= errors.New("The job can not be changed in its current state (NOT_EDITABLE)")
	ErrEmptyDocument		= errors.New("The OCR found no text in the file (EMPTY_DOCUMENT)")
)
