package usage

import "errors"

var (
	ErrInvalidPrice			= errors.New("Invalid price, use model=input/output (INVALID_PRICE)")
	ErrInvalidOcrPrice	= errors.New("Invalid OCR price, use US dollars per 1000 pages (INVALID_OCR_PRICE)")
)
