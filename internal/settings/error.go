package settings

import "errors"

var (
	ErrInvalidModel = errors.New("Invalid model, use one from LLM_MODELS (INVALID_MODEL)")
)
