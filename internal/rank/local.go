package rank

import (
	"context"
	"fmt"
	"os"

	kjarni "github.com/kjarni-ai/kjarni-go"
	"github.com/spektr/searchify/internal/config"
)

// RerankLocalONNX scores documents with kjarni's default cross-encoder in-process.
func RerankLocalONNX(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
	return rerankLocalONNX(ctx, query, documents, topN, "")
}

func rerankLocalONNX(ctx context.Context, query string, documents []string, topN int, device string) ([]RankedItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return nil, nil
	}
	if topN <= 0 || topN > len(documents) {
		topN = len(documents)
	}

	raw := device
	if raw == "" {
		raw = os.Getenv(config.EnvEmbedDevice)
	}
	parsed, err := config.ParseEmbedDevice(raw)
	if err != nil {
		return nil, fmt.Errorf("local rerank: %w", err)
	}
	device = parsed

	r, err := kjarni.NewReranker(kjarni.WithQuiet(true), kjarni.WithDevice(device))
	if err != nil {
		return nil, fmt.Errorf("local rerank: load model: %w", WrapKjarniLoadError(device, err))
	}
	defer r.Close()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var ranked []kjarni.RerankResult
	if topN < len(documents) {
		ranked, err = r.RerankTopK(query, documents, topN)
	} else {
		ranked, err = r.Rerank(query, documents)
	}
	if err != nil {
		return nil, fmt.Errorf("local rerank: %w", err)
	}

	out := make([]RankedItem, 0, len(ranked))
	for _, item := range ranked {
		if item.Index < 0 || item.Index >= len(documents) {
			continue
		}
		out = append(out, RankedItem{
			ID:    fmt.Sprintf("%d", item.Index),
			Score: float64(item.Score),
		})
	}
	return out, nil
}
