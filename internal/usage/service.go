package usage

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"time"

	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/platform/logger"
)

type Repository interface {
	Querier
}

type llmService interface {
	Model() string
}

type Service struct {
	repo			Repository
	llm				llmService
	prices		map[string]Price

	// US dollars per 1000 pages, from OCR_PRICE.
	ocrPrice	float64
}

func NewService(r Repository, l llmService, prices map[string]Price, ocrPrice float64) *Service {
	return &Service{
		repo: r,
		llm: l,
		prices: prices,
		ocrPrice: ocrPrice,
	}
}

// Saves the tokens or the pages and the cost of one model response, and writes them to the log.
func (s *Service) Log(ctx context.Context, jobID, promptVersion string, response *llm.Response) error {
	cost := s.Cost(response.Model, response.Usage)

	logger.LogInfo(
		"usage/service",
		"model response",
		slog.String("job_id", jobID),
		slog.String("model", response.Model),
		slog.String("model_version", response.ModelVersion),
		slog.String("prompt_version", promptVersion),
		slog.Int("prompt_tokens", response.Usage.PromptTokens),
		slog.Int("completion_tokens", response.Usage.CompletionTokens),
		slog.Int("pages", response.Usage.Pages),
		slog.Int64("cost_micros", cost),
		slog.Int64("duration_ms", response.Duration),
		)

	return s.repo.CreateUsage(ctx, CreateUsageParams{
		JobID: jobID,
		Model: response.Model,
		PromptVersion: promptVersion,
		PromptTokens: int64(response.Usage.PromptTokens),
		CompletionTokens: int64(response.Usage.CompletionTokens),
		Pages: int64(response.Usage.Pages),
		CostMicros: cost,
		DurationMs: response.Duration,
	})
}

// Returns the cost in micro dollars (one millionth of a dollar).
// The price is per million tokens, so the price times the tokens is the cost in micro dollars.
// An OCR request has pages and no tokens, so its cost comes from the pages. See ocrCost.
// A model without a price costs 0, and a warning is logged.
func (s *Service) Cost(model string, usage llm.Usage) int64 {
	if usage.Pages > 0 {
		return s.ocrCost(usage.Pages)
	}

	price, ok := s.prices[model]
	if !ok {
		logger.LogWarning(
			"usage/service",
			"no price for model, add it to LLM_PRICES",
			slog.String("model", model),
			)
		return 0
	}

	return int64(math.Round(
		float64(usage.PromptTokens) * price.Input +
		float64(usage.CompletionTokens) * price.Output,
		))
}

// The price is per 1000 pages, and one dollar is a million micro dollars,
// so one page costs the price times 1000 micro dollars.
func (s *Service) ocrCost(pages int) int64 {
	if s.ocrPrice == 0 {
		logger.LogWarning(
			"usage/service",
			"no price for OCR, set OCR_PRICE",
			slog.Int("pages", pages),
			)
		return 0
	}

	return int64(math.Round(float64(pages) * s.ocrPrice * 1000))
}

// Returns the price of a model from LLM_PRICES.
// The second value is false when the model has no price.
func (s *Service) Price(model string) (Price, bool) {
	price, ok := s.prices[model]
	return price, ok
}

// Returns the use of the model since midnight.
func (s *Service) Today(ctx context.Context) (*Summary, error) {
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	row, err := s.repo.GetUsageSince(ctx, midnight.Unix())
	if err != nil {
		return nil, err
	}

	return &Summary{
		Model: s.llm.Model(),
		Requests: row.Requests,
		Tokens: row.Tokens,
		CostMicros: row.CostMicros,
	}, nil
}

// Returns the last model request of a job, or nil if the job has none.
func (s *Service) GetByJob(ctx context.Context, jobID string) (*LlmUsage, error) {
	usage, err := s.repo.GetUsageByJob(ctx, jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &usage, nil
}
