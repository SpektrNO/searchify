package rank

import (
	"context"
	"strings"
	"testing"
)

func TestRerankRequiresAPIKey(t *testing.T) {
	t.Parallel()
	_, err := Rerank(context.Background(), "", "query", []string{"doc"}, 1)
	if err == nil || !strings.Contains(err.Error(), "LANGSEARCH_API_KEY") {
		t.Fatalf("expected API key error, got %v", err)
	}
}
