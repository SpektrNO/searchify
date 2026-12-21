package rank

import (
	"context"
	"fmt"

	"github.com/spektr/searchify/internal/config"
	"github.com/spektr/searchify/internal/web"
)

// Service selects local (kjarni) or LangSearch rerank from config.
type Service struct {
	Backend      config.RerankBackend
	LocalBackend config.RerankLocalBackend
	EmbedDevice  string
	Client       *web.Client

	// SpawnProcess overrides process-worker spawn (tests; avoid real ONNX).
	SpawnProcess func(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error)
	// RunONNX overrides in-process kjarni (tests).
	RunONNX func(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error)
}

// NewService builds a rerank Service from config + optional LangSearch client.
func NewService(cfg *config.Config, client *web.Client) *Service {
	if cfg == nil {
		cfg = &config.Config{}
	}
	return &Service{
		Backend:      cfg.EffectiveRerankBackend(),
		LocalBackend: cfg.EffectiveRerankLocalBackend(),
		EmbedDevice:  cfg.EffectiveEmbedDevice(),
		Client:       client,
	}
}

// LocalAvailable is a best-effort probe (no model download).
func (s *Service) LocalAvailable() bool {
	cfg := &config.Config{RerankLocalBackend: s.LocalBackend}
	return config.LocalRerankAvailable(cfg)
}

// HasLangSearch reports whether a cloud client is configured.
func (s *Service) HasLangSearch() bool {
	return s.Client != nil && s.Client.Configured()
}

// Preflight validates that rerank=true can proceed for the configured backend.
func (s *Service) Preflight() error {
	switch s.Backend {
	case config.RerankBackendLangSearch:
		if !s.HasLangSearch() {
			return fmt.Errorf("LANGSEARCH_API_KEY is required when rerank=true")
		}
		return nil
	case config.RerankBackendLocal:
		return nil
	case config.RerankBackendAuto, "":
		if s.LocalAvailable() {
			return nil
		}
		if s.HasLangSearch() {
			return nil
		}
		return fmt.Errorf("rerank unavailable: local rerank cannot run (set SEARCHIFY_RERANK_BACKEND=local after fixing SEARCHIFY_RERANK_LOCAL_BACKEND / binary), or set LANGSEARCH_API_KEY, or set SEARCHIFY_RERANK_BACKEND=langsearch")
	default:
		return fmt.Errorf("unknown SEARCHIFY_RERANK_BACKEND %q", s.Backend)
	}
}

// Rerank reorders documents using the configured provider.
func (s *Service) Rerank(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
	if len(documents) == 0 {
		return nil, nil
	}
	switch s.Backend {
	case config.RerankBackendLocal:
		return s.rerankLocal(ctx, query, documents, topN)
	case config.RerankBackendLangSearch:
		return RerankWithClient(ctx, s.Client, query, documents, topN)
	case config.RerankBackendAuto, "":
		return s.rerankAuto(ctx, query, documents, topN)
	default:
		return nil, fmt.Errorf("unknown SEARCHIFY_RERANK_BACKEND %q", s.Backend)
	}
}

func (s *Service) rerankAuto(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
	if s.LocalAvailable() {
		ranked, err := s.rerankLocal(ctx, query, documents, topN)
		if err == nil {
			return ranked, nil
		}
		if s.HasLangSearch() {
			cloud, err2 := RerankWithClient(ctx, s.Client, query, documents, topN)
			if err2 != nil {
				return nil, fmt.Errorf("local rerank failed: %v; langsearch fallback failed: %w", err, err2)
			}
			return cloud, nil
		}
		return nil, fmt.Errorf("local rerank failed: %w; set LANGSEARCH_API_KEY for cloud fallback or fix local (SEARCHIFY_RERANK_BACKEND=local)", err)
	}
	if s.HasLangSearch() {
		return RerankWithClient(ctx, s.Client, query, documents, topN)
	}
	return nil, fmt.Errorf("rerank unavailable: local rerank cannot run and LANGSEARCH_API_KEY is unset")
}

func (s *Service) rerankLocal(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
	switch s.LocalBackend {
	case config.RerankLocalProcess, "":
		if s.SpawnProcess != nil {
			return s.SpawnProcess(ctx, query, documents, topN)
		}
		return RerankProcess(ctx, query, documents, topN)
	case config.RerankLocalONNX:
		if s.RunONNX != nil {
			return s.RunONNX(ctx, query, documents, topN)
		}
		return rerankLocalONNX(ctx, query, documents, topN, s.EmbedDevice)
	default:
		return nil, fmt.Errorf("unknown SEARCHIFY_RERANK_LOCAL_BACKEND %q", s.LocalBackend)
	}
}
