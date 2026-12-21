package rank

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spektr/searchify/internal/config"
)

// processRerankRequest is stdin JSON for `searchify rerank`.
type processRerankRequest struct {
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n,omitempty"`
}

// processRerankResponse is stdout JSON from `searchify rerank`.
type processRerankResponse struct {
	Results []processRerankHit `json:"results"`
}

type processRerankHit struct {
	Index int     `json:"index"`
	Score float64 `json:"score"`
}

// RerankProcess spawns `searchify rerank` so the parent never loads ONNX.
func RerankProcess(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return nil, nil
	}
	if topN <= 0 || topN > len(documents) {
		topN = len(documents)
	}

	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("local rerank: resolve executable: %w", err)
	}

	payload, err := json.Marshal(processRerankRequest{
		Query:     query,
		Documents: documents,
		TopN:      topN,
	})
	if err != nil {
		return nil, fmt.Errorf("local rerank: encode request: %w", err)
	}

	overrides, err := rerankWorkerOverrides()
	if err != nil {
		return nil, fmt.Errorf("local rerank: %w", err)
	}
	cmd := exec.CommandContext(ctx, exe, "rerank")
	cmd.Env = environWith(overrides)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("local rerank process worker: %s", msg)
	}

	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		return nil, fmt.Errorf("local rerank process worker: empty stdout")
	}
	var resp processRerankResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		tail := strings.TrimSpace(stderr.String())
		if tail != "" {
			return nil, fmt.Errorf("local rerank process worker bad JSON: %w (%s)", err, tail)
		}
		return nil, fmt.Errorf("local rerank process worker bad JSON: %w", err)
	}

	out := make([]RankedItem, 0, len(resp.Results))
	for _, r := range resp.Results {
		if r.Index < 0 || r.Index >= len(documents) {
			continue
		}
		out = append(out, RankedItem{
			ID:    fmt.Sprintf("%d", r.Index),
			Score: r.Score,
		})
	}
	return out, nil
}

// rerankWorkerOverrides forces in-process kjarni in the child and writes the
// canonical SEARCHIFY_EMBED_DEVICE so the worker cannot miss a Load default.
func rerankWorkerOverrides() (map[string]string, error) {
	device, err := config.ParseEmbedDevice(os.Getenv(config.EnvEmbedDevice))
	if err != nil {
		return nil, err
	}
	return map[string]string{
		// Child always loads kjarni in-process; override mirrors embed worker.
		"SEARCHIFY_RERANK_LOCAL_BACKEND": "onnx",
		config.EnvEmbedDevice:            device,
	}, nil
}

func environWith(overrides map[string]string) []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+len(overrides))
	for _, e := range base {
		key, _, ok := strings.Cut(e, "=")
		if !ok {
			out = append(out, e)
			continue
		}
		if _, hit := overrides[key]; hit {
			continue
		}
		out = append(out, e)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}
