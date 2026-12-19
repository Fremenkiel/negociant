package llm

import (
	"context"
	"slices"
	"sync"
	"time"
)

type client interface {
	Complete(ctx context.Context, model string, request Request) (*Response, error)
	OCR(ctx context.Context, document Document) (*Response, error)
}

type Service struct {
	client	client
	models	[]string

	mu			sync.RWMutex
	model		string
}

// The first model in the list is the default model.
func NewService(c client, models []string) *Service {
	var model string
	if len(models) > 0 {
		model = models[0]
	}

	return &Service{
		client: c,
		models: models,
		model: model,
	}
}

func (s *Service) Models() []string { return slices.Clone(s.models) }

func (s *Service) Model() string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.model
}

// Switches the model used by Extract.
// Only models from the list given to NewService are allowed.
func (s *Service) SetModel(model string) error {
	if !slices.Contains(s.models, model) {
		return ErrInvalidModel
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.model = model

	return nil
}

// Sends one stateless request to the current model.
// The response content is JSON that matches the request schema.
func (s *Service) Extract(ctx context.Context, request Request) (*Response, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	start := time.Now()

	response, err := s.client.Complete(ctx, s.Model(), request)
	if err != nil {
		return nil, err
	}

	response.Duration = time.Since(start).Milliseconds()

	return response, nil
}

// Reads a PDF or an image with Mistral OCR and returns its Markdown in Text.
// The OCR model is fixed. The model setting only changes Extract.
func (s *Service) OCR(ctx context.Context, document Document) (*Response, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	start := time.Now()

	response, err := s.client.OCR(ctx, document)
	if err != nil {
		return nil, err
	}

	response.Duration = time.Since(start).Milliseconds()

	return response, nil
}
