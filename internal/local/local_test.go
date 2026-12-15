package local

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spektr/searchify/internal/config"
	"github.com/spektr/searchify/internal/search"
)

type stubEmbedder struct{}

func (s *stubEmbedder) Encode(text string) ([]float32, error) {
	return encodeStubVector(text), nil
}

func (s *stubEmbedder) EncodeBatch(texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		out[i] = encodeStubVector(text)
	}
	return out, nil
}

func (s *stubEmbedder) Close() error { return nil }

func encodeStubVector(text string) []float32 {
	v := make([]float32, 8)
	lower := strings.ToLower(text)
	if strings.Contains(lower, "shard") {
		v[0] = 1
	}
	if strings.Contains(lower, "partition") {
		v[1] = 1
	}
	if strings.Contains(lower, "realm") {
		v[2] = 1
	}
	norm := float32(0)
	for _, x := range v {
		norm += x * x
	}
	if norm == 0 {
		return v
	}
	norm = float32(math.Sqrt(float64(norm)))
	for i := range v {
		v[i] /= norm
	}
	return v
}

func TestIndexAndSearch(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(docs, "sample.md")
	content := "# Shard Realm\n\nThe shard_id partitions realms.\n\n## Other\n\nNothing here.\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	indexDir := filepath.Join(t.TempDir(), "index")
	cfg := &config.Config{
		Roots:      []string{root},
		IndexDir:   indexDir,
		EmbedModel: "stub",
	}

	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	svc.embedForTest = &stubEmbedder{}

	report, err := svc.IndexPaths([]string{docs}, false)
	if err != nil {
		t.Fatal(err)
	}
	if report.Indexed != 1 {
		t.Fatalf("expected 1 indexed, got %d", report.Indexed)
	}

	results, err := svc.Search(SearchParams{Query: "shard realm", Mode: search.ModeKeyword, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Results) == 0 {
		t.Fatal("expected search hits")
	}
	if results.Timing.KeywordMs < 0 {
		t.Fatal("expected non-negative keyword timing")
	}

	status, err := svc.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !status.Ready {
		t.Fatal("expected ready index")
	}
	if !status.VectorReady {
		t.Fatal("expected vector_ready after indexing")
	}

	report2, err := svc.IndexPaths([]string{docs}, false)
	if err != nil {
		t.Fatal(err)
	}
	if report2.Skipped != 1 {
		t.Fatalf("expected 1 skipped, got %d", report2.Skipped)
	}
}

func TestListIndexedFiles(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.md")
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	b := filepath.Join(sub, "b.md")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte("hello\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{
		Roots:      []string{root},
		IndexDir:   filepath.Join(t.TempDir(), "index"),
		EmbedModel: "stub",
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	svc.embedForTest = &stubEmbedder{}
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	all, err := svc.ListIndexedFiles("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 paths, got %v", all)
	}
	under, err := svc.ListIndexedFiles(sub)
	if err != nil {
		t.Fatal(err)
	}
	if len(under) != 1 || under[0] != b {
		t.Fatalf("expected only %s, got %v", b, under)
	}

	stats, err := svc.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.FileCount != 2 {
		t.Fatalf("file_count=%d", stats.FileCount)
	}
	if stats.FolderCount < 2 {
		t.Fatalf("folder_count=%d want >=2 (root + sub)", stats.FolderCount)
	}
	if stats.TotalBytes <= 0 {
		t.Fatalf("total_bytes=%d", stats.TotalBytes)
	}
	if stats.LastIndexChange == nil || *stats.LastIndexChange == "" {
		t.Fatal("expected last_index_change")
	}
	if stats.VectorChunkCount <= 0 {
		t.Fatalf("vector_chunk_count=%d", stats.VectorChunkCount)
	}
}

func TestSkipEmbedIndexesWithoutVectors(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.md")
	if err := os.WriteFile(path, []byte("hello skip embed world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Roots:            []string{root},
		IndexDir:         filepath.Join(t.TempDir(), "index"),
		EmbedModel:       "stub",
		SkipEmbed:        true,
		MaxFileBytes:     1024 * 1024,
		MaxExtractBytes:  1024 * 1024,
		MaxChunksPerFile: 64,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	// No embedder injected — SkipEmbed must not call getEmbedder.

	report, err := svc.IndexPaths([]string{root}, false)
	if err != nil {
		t.Fatal(err)
	}
	if report.Indexed != 1 {
		t.Fatalf("indexed=%d msgs=%v", report.Indexed, report.Messages)
	}
	vc, err := svc.VectorCount()
	if err != nil {
		t.Fatal(err)
	}
	if vc != 0 {
		t.Fatalf("expected 0 vectors, got %d", vc)
	}
	res, err := svc.Search(SearchParams{Query: "skip embed", Mode: search.ModeKeyword, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) == 0 {
		t.Fatal("expected keyword hits after skip-embed index")
	}
}

func TestEmbedFilesBackfill(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.md")
	if err := os.WriteFile(path, []byte("backfill embed vectors please\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Roots:            []string{root},
		IndexDir:         filepath.Join(t.TempDir(), "index"),
		EmbedModel:       "stub",
		SkipEmbed:        true,
		MaxFileBytes:     1024 * 1024,
		MaxExtractBytes:  1024 * 1024,
		MaxChunksPerFile: 64,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	svc.embedForTest = &stubEmbedder{}

	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}
	vc, err := svc.VectorCount()
	if err != nil {
		t.Fatal(err)
	}
	if vc != 0 {
		t.Fatalf("expected 0 vectors after skip-embed, got %d", vc)
	}

	cfg.SkipEmbed = false
	cfg.EmbedBackend = config.EmbedBackendONNX
	report, err := svc.EmbedFiles([]string{path}, EmbedOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Embedded < 1 {
		t.Fatalf("embedded=%d msgs=%v", report.Embedded, report.Messages)
	}
	vc, err = svc.VectorCount()
	if err != nil {
		t.Fatal(err)
	}
	if vc < 1 {
		t.Fatalf("expected vectors after embed, got %d", vc)
	}
}

func TestProcessEmbedBackendSpawnsWorker(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "b.md")
	if err := os.WriteFile(path, []byte("process backend spawn test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Roots:            []string{root},
		IndexDir:         filepath.Join(t.TempDir(), "index"),
		EmbedModel:       "stub",
		EmbedBackend:     config.EmbedBackendProcess,
		MaxFileBytes:     1024 * 1024,
		MaxExtractBytes:  1024 * 1024,
		MaxChunksPerFile: 64,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	svc.embedForTest = &stubEmbedder{}

	var spawned string
	svc.spawnEmbedForTest = func(p string) error {
		spawned = p
		worker, err := NewService(cfg)
		if err != nil {
			return err
		}
		defer worker.Close()
		worker.embedForTest = &stubEmbedder{}
		_, err = worker.EmbedFiles([]string{p}, EmbedOptions{})
		return err
	}

	report, err := svc.IndexPaths([]string{path}, false)
	if err != nil {
		t.Fatal(err)
	}
	if report.Indexed != 1 {
		t.Fatalf("indexed=%d msgs=%v", report.Indexed, report.Messages)
	}
	if spawned != path {
		t.Fatalf("spawn path=%q want %q", spawned, path)
	}
	vc, err := svc.VectorCount()
	if err != nil {
		t.Fatal(err)
	}
	if vc < 1 {
		t.Fatalf("expected vectors via spawn worker, got %d", vc)
	}
}

func TestHybridFindsParaphrase(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "realms.md")
	content := "Each realm is scoped by shard_id for isolation.\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Roots:      []string{root},
		IndexDir:   filepath.Join(t.TempDir(), "index"),
		EmbedModel: "stub",
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	svc.embedForTest = &stubEmbedder{}

	if _, err := svc.IndexPaths([]string{path}, false); err != nil {
		t.Fatal(err)
	}

	keyword, err := svc.Search(SearchParams{
		Query: "how are realms partitioned",
		Mode:  search.ModeKeyword,
		Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(keyword.Results) > 0 {
		t.Log("keyword unexpectedly matched; continuing")
	}

	vector, err := svc.Search(SearchParams{
		Query: "how are realms partitioned",
		Mode:  search.ModeVector,
		Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(vector.Results) == 0 {
		t.Fatal("expected vector hit for paraphrase query")
	}

	hybrid, err := svc.Search(SearchParams{
		Query: "how are realms partitioned",
		Mode:  search.ModeHybrid,
		Limit: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hybrid.Results) == 0 {
		t.Fatal("expected hybrid hit for paraphrase query")
	}
	if hybrid.Timing.KeywordMs < 0 || hybrid.Timing.VectorMs < 0 {
		t.Fatal("expected non-negative hybrid leg timings")
	}
}

func TestBuildFTSQuery(t *testing.T) {
	tests := []struct {
		raw    string
		termOp string
		want   string
		err    string
	}{
		{raw: `shard "realm"`, termOp: "and", want: `"shard" AND "realm"`},
		{raw: `shard "realm"`, termOp: "", want: `"shard" AND "realm"`},
		{raw: `shard "realm"`, termOp: "   ", want: `"shard" AND "realm"`},
		{raw: `"beta alpha"`, termOp: "and", want: `"beta alpha"`},
		{raw: `"beta alpha"`, termOp: "or", want: `"beta alpha"`},
		{raw: "beta alpha", termOp: "and", want: `"beta" AND "alpha"`},
		{raw: "beta alpha", termOp: "", want: `"beta" AND "alpha"`},
		{raw: "beta alpha", termOp: "or", want: `"beta" OR "alpha"`},
		{raw: `"beta alpha" gamma`, termOp: "and", want: `"beta alpha" AND "gamma"`},
		{raw: `"beta alpha" gamma`, termOp: "or", want: `"beta alpha" OR "gamma"`},
		{raw: `"beta alpha" "gamma delta"`, termOp: "and", want: `"beta alpha" AND "gamma delta"`},
		{raw: "beta OR alpha", termOp: "and", want: `"beta" AND "OR" AND "alpha"`},
		{raw: "beta OR alpha", termOp: "or", want: `"beta" OR "OR" OR "alpha"`},
		{raw: `"beta  alpha"`, termOp: "and", want: `"beta  alpha"`},
		{raw: `"beta alpha`, termOp: "and", want: `"beta" AND "alpha"`},
		{raw: `'beta alpha'`, termOp: "and", want: `"beta" AND "alpha"`},
		{raw: `"foo"bar`, termOp: "and", want: `"foo" AND "bar"`},
		{raw: `foo"bar baz"`, termOp: "and", want: `"foo""bar" AND "baz"`},
		{raw: "text:beta", termOp: "and", want: `"text:beta"`},
		{raw: "beta*", termOp: "and", want: `"beta*"`},
		{raw: "beta-alpha", termOp: "and", want: `"beta-alpha"`},
		{raw: `""`, termOp: "and", want: ""},
		{raw: `"   "`, termOp: "and", want: ""},
		{raw: `"`, termOp: "and", want: ""},
		{raw: "beta alpha", termOp: "not", err: `unknown term_op "not"`},
		{raw: `""`, termOp: "not", err: `unknown term_op "not"`},
		{raw: "beta alpha", termOp: " not ", err: `unknown term_op " not "`},
		{raw: "beta alpha", termOp: "near", err: `unknown term_op "near"`},
		{raw: "beta alpha", termOp: "&&", err: `unknown term_op "&&"`},
		{raw: "beta alpha", termOp: "AND", want: `"beta" AND "alpha"`},
		{raw: "beta alpha", termOp: "Or", want: `"beta" OR "alpha"`},
		{raw: `"foo\"bar"`, termOp: "and", want: `"foo\" AND "bar"`},
	}
	for _, tc := range tests {
		got, err := buildFTSQuery(tc.raw, tc.termOp)
		if tc.err != "" {
			if err == nil || err.Error() != tc.err {
				t.Fatalf("buildFTSQuery(%q, %q) err = %v, want %q", tc.raw, tc.termOp, err, tc.err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("buildFTSQuery(%q, %q): %v", tc.raw, tc.termOp, err)
		}
		if got != tc.want {
			t.Fatalf("buildFTSQuery(%q, %q) = %q, want %q", tc.raw, tc.termOp, got, tc.want)
		}
	}
}

func TestSearchSnippetMax(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "UNIQUE_SNIPPET_TOKEN " + strings.Repeat("x", 800)
	if err := os.WriteFile(filepath.Join(docs, "long.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Roots:        []string{root},
		IndexDir:     t.TempDir(),
		EmbedModel:   "stub",
		SkipEmbed:    true,
		SnippetChars: 300,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if _, err := svc.IndexPaths([]string{docs}, false); err != nil {
		t.Fatal(err)
	}

	short, err := svc.Search(SearchParams{Query: "UNIQUE_SNIPPET_TOKEN", Mode: search.ModeKeyword, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(short.Results) == 0 {
		t.Fatal("expected hit")
	}
	if len(short.Results[0].Snippet) > 306 { // ≤300 content + optional "..."
		t.Fatalf("default snippet too long: %d", len(short.Results[0].Snippet))
	}

	long, err := svc.Search(SearchParams{
		Query:      "UNIQUE_SNIPPET_TOKEN",
		Mode:       search.ModeKeyword,
		Limit:      1,
		SnippetMax: 600,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(long.Results) == 0 {
		t.Fatal("expected hit")
	}
	if len(long.Results[0].Snippet) <= len(short.Results[0].Snippet) {
		t.Fatalf("snippet_max=600 should be longer than default; got %d vs %d",
			len(long.Results[0].Snippet), len(short.Results[0].Snippet))
	}
	if len(long.Results[0].Snippet) > 606 {
		t.Fatalf("snippet_max=600 too long: %d", len(long.Results[0].Snippet))
	}
}

func TestSearchSnippetAnchorsMatch(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("pad ", 80) + "ANCHOR_SNIPPET_TOKEN mid context " + strings.Repeat("tail ", 80)
	if err := os.WriteFile(filepath.Join(docs, "mid.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Roots:        []string{root},
		IndexDir:     t.TempDir(),
		EmbedModel:   "stub",
		SkipEmbed:    true,
		SnippetChars: 80,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if _, err := svc.IndexPaths([]string{docs}, false); err != nil {
		t.Fatal(err)
	}

	out, err := svc.Search(SearchParams{Query: "ANCHOR_SNIPPET_TOKEN", Mode: search.ModeKeyword, Limit: 1, SnippetMax: 80})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) == 0 {
		t.Fatal("expected hit")
	}
	snip := out.Results[0].Snippet
	if !strings.Contains(snip, "ANCHOR_SNIPPET_TOKEN") {
		t.Fatalf("snippet should include match: %q", snip)
	}
	if !strings.HasPrefix(snip, "...") {
		t.Fatalf("expected leading ellipsis when match is mid-chunk: %q", snip)
	}
}

func TestSearchPDFPageNumber(t *testing.T) {
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.MkdirAll(docs, 0o755); err != nil {
		t.Fatal(err)
	}
	// Simulate pdftotext page breaks with form-feeds.
	body := "alpha pageone UNIQUE_PAGE_TOKEN\fbravo pagetwo OTHER_TOKEN\n"
	if err := os.WriteFile(filepath.Join(docs, "deck.txt"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		Roots:      []string{root},
		IndexDir:   t.TempDir(),
		EmbedModel: "stub",
		SkipEmbed:  true,
		TextOnly:   true,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if _, err := svc.IndexPaths([]string{docs}, false); err != nil {
		t.Fatal(err)
	}

	out, err := svc.Search(SearchParams{Query: "UNIQUE_PAGE_TOKEN", Mode: search.ModeKeyword, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) == 0 {
		t.Fatal("expected hit")
	}
	hit := out.Results[0]
	if hit.Page != 1 {
		t.Fatalf("page=%d want 1 title=%q", hit.Page, hit.Title)
	}
	if !strings.Contains(hit.Title, ":p.1") {
		t.Fatalf("title=%q want :p.1", hit.Title)
	}

	out2, err := svc.Search(SearchParams{Query: "OTHER_TOKEN", Mode: search.ModeKeyword, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(out2.Results) == 0 {
		t.Fatal("expected page-2 hit")
	}
	if out2.Results[0].Page != 2 {
		t.Fatalf("page=%d want 2", out2.Results[0].Page)
	}
}
