package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/spektr/searchify/internal/config"
	"github.com/spektr/searchify/internal/rank"
)

func TestSearchLocalRerankLangSearchRequiresKey(t *testing.T) {
	s := testServer(t, "secret")
	s.cfg.RerankBackend = config.RerankBackendLangSearch
	s.rerank = rank.NewService(s.cfg, s.web)

	_, _, err := s.executeSearchLocal(context.Background(), searchLocalInput{
		Query:  "anything",
		Rerank: true,
		Mode:   "keyword",
	})
	if err == nil || !strings.Contains(err.Error(), "LANGSEARCH_API_KEY is required") {
		t.Fatalf("got %v", err)
	}
}

func TestSearchLocalRerankLocalNoKey(t *testing.T) {
	s := testServer(t, "secret")
	s.cfg.RerankBackend = config.RerankBackendLocal
	s.cfg.RerankLocalBackend = config.RerankLocalProcess
	s.rerank = rank.NewService(s.cfg, s.web)
	called := false
	s.rerank.SpawnProcess = func(ctx context.Context, query string, documents []string, topN int) ([]rank.RankedItem, error) {
		called = true
		items := make([]rank.RankedItem, len(documents))
		for i := range documents {
			items[i] = rank.RankedItem{ID: strconv.Itoa(i), Score: float64(100 - i)}
		}
		return items, nil
	}

	doc := filepath.Join(s.cfg.Roots[0], "rerank.md")
	if err := os.WriteFile(doc, []byte("alpha beta gamma document for local rerank\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.local.IndexPaths([]string{doc}, false); err != nil {
		t.Fatal(err)
	}

	out, _, err := s.executeSearchLocal(context.Background(), searchLocalInput{
		Query:  "alpha beta",
		Rerank: true,
		Mode:   "keyword",
		Limit:  5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Count == 0 {
		t.Fatal("expected hits")
	}
	if !called {
		t.Fatal("expected process spawn")
	}
	if out.Timing == nil || out.Timing.RerankMs == nil {
		t.Fatal("expected timing.rerank_ms")
	}
}

func TestIndexStatusRerankFields(t *testing.T) {
	s := testServer(t, "secret")
	s.cfg.RerankBackend = config.RerankBackendAuto
	s.cfg.RerankLocalBackend = config.RerankLocalProcess
	s.rerank = rank.NewService(s.cfg, s.web)

	_, out, err := s.indexStatus(context.Background(), nil, indexStatusInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status.RerankBackend != "auto" {
		t.Fatalf("rerank_backend=%q", out.Status.RerankBackend)
	}
	if out.Status.RerankLocalBackend != "process" {
		t.Fatalf("rerank_local_backend=%q", out.Status.RerankLocalBackend)
	}
	if !out.Status.LocalRerankAvailable {
		t.Fatal("expected local_rerank_available")
	}
	if strings.Contains(out.Status.Message, "rerank unavailable") {
		t.Fatalf("message should not claim rerank unavailable: %q", out.Status.Message)
	}
	if out.Status.EmbedDevice != "cpu" {
		t.Fatalf("embed_device=%q", out.Status.EmbedDevice)
	}

	s.cfg.EmbedDevice = "GPU"
	_, out, err = s.indexStatus(context.Background(), nil, indexStatusInput{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status.EmbedDevice != "gpu" {
		t.Fatalf("embed_device gpu=%q", out.Status.EmbedDevice)
	}
}
