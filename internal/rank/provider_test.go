package rank

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spektr/searchify/internal/config"
	"github.com/spektr/searchify/internal/web"
)

func TestPreflightLangSearchRequiresKey(t *testing.T) {
	t.Parallel()
	svc := &Service{
		Backend: config.RerankBackendLangSearch,
		Client:  web.NewClient(""),
	}
	err := svc.Preflight()
	if err == nil || !strings.Contains(err.Error(), "LANGSEARCH_API_KEY is required") {
		t.Fatalf("got %v", err)
	}
}

func TestPreflightLocalNoKey(t *testing.T) {
	t.Parallel()
	svc := &Service{
		Backend:      config.RerankBackendLocal,
		LocalBackend: config.RerankLocalONNX,
		Client:       web.NewClient(""),
	}
	if err := svc.Preflight(); err != nil {
		t.Fatal(err)
	}
}

func TestPreflightAutoWithoutLocalOrKey(t *testing.T) {
	t.Parallel()
	// Unknown local backend → LocalAvailable false; no key → clear dual error.
	svc := &Service{
		Backend:      config.RerankBackendAuto,
		LocalBackend: config.RerankLocalBackend("none"),
		Client:       web.NewClient(""),
	}
	err := svc.Preflight()
	if err == nil || !strings.Contains(err.Error(), "rerank unavailable") {
		t.Fatalf("got %v", err)
	}
}

func TestPreflightAutoWithLocalAvailable(t *testing.T) {
	t.Parallel()
	svc := &Service{
		Backend:      config.RerankBackendAuto,
		LocalBackend: config.RerankLocalProcess,
		Client:       web.NewClient(""),
	}
	if err := svc.Preflight(); err != nil {
		t.Fatalf("auto with local available should pass: %v", err)
	}
}

func TestRerankLocalUsesSpawnHook(t *testing.T) {
	t.Parallel()
	called := false
	svc := &Service{
		Backend:      config.RerankBackendLocal,
		LocalBackend: config.RerankLocalProcess,
		SpawnProcess: func(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
			called = true
			if query != "q" || len(documents) != 2 || topN != 1 {
				t.Fatalf("unexpected args q=%q docs=%v topN=%d", query, documents, topN)
			}
			return []RankedItem{{ID: "1", Score: 0.9}}, nil
		},
	}
	got, err := svc.Rerank(context.Background(), "q", []string{"a", "b"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("spawn not called")
	}
	if len(got) != 1 || got[0].ID != "1" || got[0].Score != 0.9 {
		t.Fatalf("got %#v", got)
	}
}

func TestRerankLocalONNXHook(t *testing.T) {
	t.Parallel()
	svc := &Service{
		Backend:      config.RerankBackendLocal,
		LocalBackend: config.RerankLocalONNX,
		RunONNX: func(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
			return []RankedItem{{ID: "0", Score: 0.5}}, nil
		},
	}
	got, err := svc.Rerank(context.Background(), "q", []string{"only"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "0" {
		t.Fatalf("got %#v", got)
	}
}

func TestRerankAutoFallbackToLangSearch(t *testing.T) {
	t.Parallel()
	// Local fails; cloud client present but RerankWithClient needs real HTTP —
	// inject local failure then use a Client that isn't configured so we assert
	// the combined error path without network. Separate test for successful
	// cloud fallback uses SpawnProcess failure + configured client mock via
	// nil client configured check.
	svc := &Service{
		Backend:      config.RerankBackendAuto,
		LocalBackend: config.RerankLocalProcess,
		Client:       web.NewClient(""),
		SpawnProcess: func(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
			return nil, errors.New("spawn boom")
		},
	}
	_, err := svc.Rerank(context.Background(), "q", []string{"a"}, 1)
	if err == nil || !strings.Contains(err.Error(), "local rerank failed") || !strings.Contains(err.Error(), "LANGSEARCH_API_KEY") {
		t.Fatalf("got %v", err)
	}
}

func TestRerankAutoFallbackUsesCloudWhenKeySet(t *testing.T) {
	t.Parallel()
	// Spawn fails; configured key triggers LangSearch fallback (network fails → both named).
	svc := &Service{
		Backend:      config.RerankBackendAuto,
		LocalBackend: config.RerankLocalProcess,
		Client:       web.NewClient("test-key-not-for-live"),
		SpawnProcess: func(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
			return nil, errors.New("spawn boom")
		},
	}
	_, err := svc.Rerank(context.Background(), "q", []string{"a"}, 1)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "local rerank failed") || !strings.Contains(err.Error(), "langsearch fallback failed") {
		t.Fatalf("want both backends named, got %v", err)
	}
}

func TestRerankFalsePathNeverCalled(t *testing.T) {
	t.Parallel()
	// Empty docs → skip (mirrors MCP empty results).
	svc := &Service{
		Backend: config.RerankBackendLocal,
		SpawnProcess: func(ctx context.Context, query string, documents []string, topN int) ([]RankedItem, error) {
			t.Fatal("should not spawn")
			return nil, nil
		},
	}
	got, err := svc.Rerank(context.Background(), "q", nil, 1)
	if err != nil || got != nil {
		t.Fatalf("got %v err=%v", got, err)
	}
}

func TestLangSearchPathRegression(t *testing.T) {
	t.Parallel()
	svc := &Service{
		Backend: config.RerankBackendLangSearch,
		Client:  web.NewClient(""),
	}
	_, err := svc.Rerank(context.Background(), "q", []string{"a"}, 1)
	if err == nil || !strings.Contains(err.Error(), "LANGSEARCH_API_KEY") {
		t.Fatalf("got %v", err)
	}
}
