package llm

import "errors"

var (
	ErrInvalidModel		= errors.New("Invalid model (INVALID_MODEL)")
	ErrRequestFailed	= errors.New("Request to model failed (REQUEST_FAILED)")
	ErrEmptyResponse	= errors.New("Model returned no content (EMPTY_RESPONSE)")
	ErrTruncated			= errors.New("Model response was cut off (TRUNCATED)")
	ErrInvalidResponse	= errors.New("Model response does not match the schema (INVALID_RESPONSE)")
)
