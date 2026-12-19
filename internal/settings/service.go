package settings

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"

	"github.com/fremenkiel/negociant/internal/platform/logger"
)

type Repository interface {
	Querier
}

type llmService interface {
	Model() string
	Models() []string
	SetModel(model string) error
}

type Service struct {
	repo	Repository
	llm		llmService
}

func NewService(r Repository, l llmService) *Service {
	return &Service{
		repo: r,
		llm: l,
	}
}

// Switches the model to the one that the user saved.
// Without a saved model, or when the saved model is no longer in LLM_MODELS,
// the first model in LLM_MODELS stays.
func (s *Service) Load(ctx context.Context) error {
	model, err := s.repo.GetSetting(ctx, KeyModel)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	if err := s.llm.SetModel(model); err != nil {
		logger.LogWarning(
			"settings/service",
			"saved model is not in LLM_MODELS, the default model is used",
			slog.String("model", model),
			)
	}

	return nil
}

func (s *Service) Get() Settings {
	return Settings{
		Model: s.llm.Model(),
		Models: s.llm.Models(),
		Provider: ProviderGoogle,
	}
}

// Saves the model and uses it for the next extraction.
// The model is saved first, so a failed save does not change the model.
func (s *Service) SetModel(ctx context.Context, model string) error {
	if !slices.Contains(s.llm.Models(), model) {
		return ErrInvalidModel
	}

	if err := s.repo.SetSetting(ctx, SetSettingParams{Key: KeyModel, Value: model}); err != nil {
		return err
	}

	return s.llm.SetModel(model)
}
