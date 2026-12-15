package local

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spektr/searchify/internal/search"
)

func TestKeywordBM25OrdersBestFirst(t *testing.T) {
	// FTS5 bm25() is commonly ≤ 0 with more negative = better; results must be ASC
	// so the strongest match is Results[0] (and keyword_rank 1 for hybrid RRF).
	root := t.TempDir()
	strong := filepath.Join(root, "strong.md")
	weak := filepath.Join(root, "weak.md")
	if err := os.WriteFile(strong, []byte("BM25ORDER BM25ORDER BM25ORDER BM25ORDER BM25ORDER\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(weak, []byte("BM25ORDER once only among filler words here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	out, err := svc.Search(SearchParams{Query: "BM25ORDER", Mode: search.ModeKeyword, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) < 2 {
		t.Fatalf("expected ≥2 hits, got %d", len(out.Results))
	}
	if out.Results[0].Score >= out.Results[1].Score {
		t.Fatalf("best BM25 should be first (more negative): %#v then %#v", out.Results[0].Score, out.Results[1].Score)
	}
	if filepath.Base(out.Results[0].Path) != "strong.md" {
		t.Fatalf("expected strong.md first, got %s", out.Results[0].Path)
	}
}

func TestLegScoresKeywordOnly(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "kw.md")
	if err := os.WriteFile(path, []byte("LEG_SCORE_TOKEN alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	out, err := svc.Search(SearchParams{Query: "LEG_SCORE_TOKEN", Mode: search.ModeKeyword, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) == 0 {
		t.Fatal("expected hits")
	}
	r := out.Results[0]
	if r.KeywordScore == nil {
		t.Fatal("expected keyword_score")
	}
	if r.KeywordRank == nil || *r.KeywordRank != 1 {
		t.Fatalf("expected keyword_rank=1, got %v", r.KeywordRank)
	}
	if r.VectorScore != nil || r.VectorRank != nil {
		t.Fatalf("vector leg must be omitted in keyword mode: %+v", r)
	}
	if r.Score != *r.KeywordScore {
		t.Fatalf("keyword mode score should equal keyword_score: score=%v kw=%v", r.Score, *r.KeywordScore)
	}
}

func TestLegScoresVectorOnly(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "vec.md")
	if err := os.WriteFile(path, []byte("LEG_VEC_TOKEN beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	out, err := svc.Search(SearchParams{Query: "LEG_VEC_TOKEN", Mode: search.ModeVector, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) == 0 {
		t.Fatal("expected hits")
	}
	r := out.Results[0]
	if r.VectorScore == nil {
		t.Fatal("expected vector_score")
	}
	if r.VectorRank == nil || *r.VectorRank != 1 {
		t.Fatalf("expected vector_rank=1, got %v", r.VectorRank)
	}
	if r.KeywordScore != nil || r.KeywordRank != nil {
		t.Fatalf("keyword leg must be omitted in vector mode: %+v", r)
	}
	if r.Score != *r.VectorScore {
		t.Fatalf("vector mode score should equal vector_score: score=%v vec=%v", r.Score, *r.VectorScore)
	}
}

func TestLegScoresPhraseOmitsKeywordOnGap(t *testing.T) {
	root := t.TempDir()
	phrasePath := filepath.Join(root, "phrase.md")
	gapPath := filepath.Join(root, "gap.md")
	if err := os.WriteFile(phrasePath, []byte("beta alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gapPath, []byte("beta xxx alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	keyword, err := svc.Search(SearchParams{
		Query: `"beta alpha"`,
		Mode:  search.ModeKeyword,
		Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(keyword.Results) != 1 || keyword.Results[0].Path != phrasePath {
		t.Fatalf("keyword phrase hits: %+v", keyword.Results)
	}
	hit := keyword.Results[0]
	if hit.KeywordScore == nil || hit.KeywordRank == nil {
		t.Fatalf("phrase hit missing keyword leg: %+v", hit)
	}
	if hit.VectorScore != nil || hit.VectorRank != nil {
		t.Fatalf("keyword mode must omit vector fields: %+v", hit)
	}

	hybrid, err := svc.Search(SearchParams{
		Query: `"beta alpha"`,
		Mode:  search.ModeHybrid,
		Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	var phraseHit, gapHit *search.Result
	for i := range hybrid.Results {
		switch hybrid.Results[i].Path {
		case phrasePath:
			phraseHit = &hybrid.Results[i]
		case gapPath:
			gapHit = &hybrid.Results[i]
		}
	}
	if phraseHit == nil || phraseHit.KeywordScore == nil {
		t.Fatalf("hybrid phrase hit missing keyword_score: %+v", hybrid.Results)
	}
	if gapHit != nil && gapHit.KeywordScore != nil {
		t.Fatalf("gap chunk must not carry keyword_score: %+v", *gapHit)
	}
}

func TestLegScoresHybridBothLegs(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "hy.md")
	if err := os.WriteFile(path, []byte("LEG_HYBRID_TOKEN gamma delta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	out, err := svc.Search(SearchParams{Query: "LEG_HYBRID_TOKEN", Mode: search.ModeHybrid, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) == 0 {
		t.Fatal("expected hits")
	}
	r := out.Results[0]
	if r.KeywordScore == nil || r.VectorScore == nil {
		t.Fatalf("hybrid hit on both legs needs both scores: kw=%v vec=%v", r.KeywordScore, r.VectorScore)
	}
	if r.KeywordRank == nil || r.VectorRank == nil {
		t.Fatalf("expected both ranks: kw=%v vec=%v", r.KeywordRank, r.VectorRank)
	}
	if *r.KeywordRank < 1 || *r.VectorRank < 1 {
		t.Fatalf("ranks must be 1-based: kw=%d vec=%d", *r.KeywordRank, *r.VectorRank)
	}
}
