package tasting

import "errors"

var (
	ErrNoTastings	= errors.New("Keep at least one tasting, or discard the job (NO_TASTINGS)")
	ErrMissingWine	= errors.New("Each tasting needs a producer or a wine name (MISSING_WINE)")
	ErrInvalidDate	= errors.New("Enter the date of the tasting as YYYY-MM-DD (INVALID_DATE)")
)
