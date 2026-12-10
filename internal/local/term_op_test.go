package local

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/spektr/searchify/internal/search"
)

func TestKeywordPhraseAdjacency(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"adj.md":       "beta alpha\n",
		"hyphen.md":    "beta-alpha\n",
		"comma.md":     "beta, alpha\n",
		"upper.md":     "BETA ALPHA\n",
		"newline.md":   "beta\nalpha\n",
		"spaces.md":    "beta  alpha\n",
		"cafe.md":      "café menu\n",
		"gap.md":       "beta xxx alpha\n",
		"reverse.md":   "alpha beta\n",
		"onlybeta.md":  "beta\n",
		"onlygamma.md": "gamma\n",
		"both.md":      "beta alpha gamma\n",
		"orlit.md":     "beta or alpha\n",
	}
	paths := writeSearchDocs(t, root, files)
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	phrase := keywordSearch(t, svc, `"beta alpha"`, "")
	for _, name := range []string{"adj.md", "hyphen.md", "comma.md", "upper.md", "newline.md", "spaces.md", "both.md"} {
		if !phraseHas(phrase, paths[name]) {
			t.Fatalf("phrase %s missing from hits: %+v", name, phrase.Results)
		}
	}
	for _, name := range []string{"gap.md", "reverse.md", "onlybeta.md", "onlygamma.md", "orlit.md"} {
		if phraseHas(phrase, paths[name]) {
			t.Fatalf("phrase unexpectedly hit %s", name)
		}
	}

	cafe := keywordSearch(t, svc, `"cafe"`, "and")
	if !phraseHas(cafe, paths["cafe.md"]) {
		t.Fatalf("diacritic phrase missed café: %+v", cafe.Results)
	}

	dashed, err := svc.Search(SearchParams{
		Query: `"---"`,
		Mode:  search.ModeKeyword,
		Limit: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if dashed.Results == nil || len(dashed.Results) != 0 {
		t.Fatalf(`"---" want empty success, got %+v`, dashed.Results)
	}
}

func TestKeywordPhraseMissIsEmptySuccess(t *testing.T) {
	for _, body := range []string{"beta xxx alpha\n", "alpha beta\n"} {
		root := t.TempDir()
		path := filepath.Join(root, "miss.md")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		svc := newTestSearchService(t, root)
		if _, err := svc.IndexPaths([]string{root}, false); err != nil {
			t.Fatal(err)
		}
		out, err := svc.Search(SearchParams{
			Query: `"beta alpha"`,
			Mode:  search.ModeKeyword,
			Limit: 10,
		})
		if err != nil {
			t.Fatalf("body %q: %v", body, err)
		}
		if out.Results == nil || len(out.Results) != 0 {
			t.Fatalf("body %q: got %+v", body, out.Results)
		}
		encoded, err := json.Marshal(out.Results)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != "[]" {
			t.Fatalf("body %q encoded %s", body, encoded)
		}
	}
}

func TestKeywordTermOpAndOr(t *testing.T) {
	root := t.TempDir()
	paths := writeSearchDocs(t, root, map[string]string{
		"gap.md":      "beta xxx alpha\n",
		"reverse.md":  "alpha beta\n",
		"onlybeta.md": "beta\n",
		"adj.md":      "beta alpha\n",
	})
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	and := keywordSearch(t, svc, "beta alpha", "")
	if !phraseHas(and, paths["gap.md"]) || !phraseHas(and, paths["reverse.md"]) {
		t.Fatalf("default and missed gap or reverse: %+v", and.Results)
	}
	if phraseHas(and, paths["onlybeta.md"]) {
		t.Fatal("default and hit only-beta")
	}

	explicitAnd := keywordSearch(t, svc, "beta alpha", "and")
	if phraseHas(explicitAnd, paths["onlybeta.md"]) {
		t.Fatal("term_op=and hit only-beta")
	}

	or := keywordSearch(t, svc, "beta alpha", "or")
	if !phraseHas(or, paths["onlybeta.md"]) {
		t.Fatalf("term_op=or missed only-beta: %+v", or.Results)
	}

	hyphen := keywordSearch(t, svc, "beta-alpha", "and")
	if !phraseHas(hyphen, paths["adj.md"]) {
		t.Fatalf("unquoted beta-alpha missed beta alpha: %+v", hyphen.Results)
	}
	if phraseHas(hyphen, paths["gap.md"]) {
		t.Fatal("unquoted beta-alpha hit beta xxx alpha")
	}
}

func TestKeywordPhraseWithTermOp(t *testing.T) {
	root := t.TempDir()
	paths := writeSearchDocs(t, root, map[string]string{
		"adj.md":       "beta alpha\n",
		"onlygamma.md": "gamma\n",
		"both.md":      "beta alpha gamma\n",
	})
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	or := keywordSearch(t, svc, `"beta alpha" gamma`, "or")
	if !phraseHas(or, paths["adj.md"]) || !phraseHas(or, paths["onlygamma.md"]) {
		t.Fatalf("or missed phrase or gamma: %+v", or.Results)
	}

	and := keywordSearch(t, svc, `"beta alpha" gamma`, "and")
	if phraseHas(and, paths["onlygamma.md"]) {
		t.Fatal("and hit only-gamma")
	}
	if !phraseHas(and, paths["both.md"]) {
		t.Fatalf("and missed phrase+gamma: %+v", and.Results)
	}
	if phraseHas(and, paths["adj.md"]) {
		t.Fatal("and hit phrase without gamma")
	}
}

func TestKeywordBooleanWordsAreLiterals(t *testing.T) {
	root := t.TempDir()
	paths := writeSearchDocs(t, root, map[string]string{
		"noor.md": "beta alpha\n",
		"or.md":   "beta or alpha\n",
	})
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	out := keywordSearch(t, svc, "beta OR alpha", "")
	if phraseHas(out, paths["noor.md"]) {
		t.Fatal("literal OR matched a chunk without token or")
	}
	if !phraseHas(out, paths["or.md"]) {
		t.Fatalf("literal OR missed beta or alpha: %+v", out.Results)
	}
}

func TestTermOpValidationAndEmptyAllow(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.md")
	if err := os.WriteFile(path, []byte("beta alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	for _, mode := range []search.Mode{search.ModeKeyword, search.ModeVector, search.ModeHybrid} {
		_, err := svc.Search(SearchParams{
			Query:  "beta alpha",
			TermOp: "not",
			Mode:   mode,
			Limit:  5,
		})
		if err == nil || err.Error() != `unknown term_op "not"` {
			t.Fatalf("mode %s err = %v", mode, err)
		}
	}

	_, err := svc.Search(SearchParams{
		Query:  `""`,
		TermOp: "not",
		Mode:   search.ModeKeyword,
		Allow:  &PathAllow{},
	})
	if err == nil || err.Error() != `unknown term_op "not"` {
		t.Fatalf("empty allow bad term_op err = %v", err)
	}

	empty, err := svc.Search(SearchParams{
		Query:  `"beta alpha"`,
		TermOp: "or",
		Mode:   search.ModeKeyword,
		Allow:  &PathAllow{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Results) != 0 {
		t.Fatalf("empty allow returned %+v", empty.Results)
	}

	_, err = svc.Search(SearchParams{
		Query: `""`,
		Mode:  search.ModeKeyword,
	})
	if err == nil || err.Error() != "query has no searchable terms" {
		t.Fatalf("empty phrase err = %v", err)
	}
}

func TestVectorIgnoresValidTermOp(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "realms.md")
	if err := os.WriteFile(path, []byte("The shard realm is partitioned.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := newTestSearchService(t, root)
	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}
	cap := &captureEmbedder{}
	svc.embedForTest = cap

	const raw = `shard "realm"`
	out, err := svc.Search(SearchParams{
		Query:  raw,
		TermOp: "or",
		Mode:   search.ModeVector,
		Limit:  5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) == 0 {
		t.Fatal("expected vector hits")
	}
	if len(cap.texts) != 1 || cap.texts[0] != raw {
		t.Fatalf("embedded %q, want raw query %q", cap.texts, raw)
	}
	for _, r := range out.Results {
		if r.KeywordScore != nil || r.KeywordRank != nil {
			t.Fatalf("vector hit must omit keyword fields: %+v", r)
		}
	}

	cap.texts = nil
	_, err = svc.Search(SearchParams{
		Query:  raw,
		TermOp: "not",
		Mode:   search.ModeVector,
		Limit:  5,
	})
	if err == nil || err.Error() != `unknown term_op "not"` {
		t.Fatalf("vector bad term_op err = %v", err)
	}
	if len(cap.texts) != 0 {
		t.Fatalf("invalid term_op embedded %q", cap.texts)
	}
}

func writeSearchDocs(t *testing.T, root string, files map[string]string) map[string]string {
	t.Helper()
	paths := make(map[string]string, len(files))
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		paths[name] = path
	}
	return paths
}

func keywordSearch(t *testing.T, svc *Service, query, termOp string) SearchOutcome {
	t.Helper()
	out, err := svc.Search(SearchParams{
		Query:  query,
		TermOp: termOp,
		Mode:   search.ModeKeyword,
		Limit:  20,
	})
	if err != nil {
		t.Fatalf("query %q term_op %q: %v", query, termOp, err)
	}
	return out
}

func phraseHas(out SearchOutcome, path string) bool {
	for _, r := range out.Results {
		if r.Path == path {
			return true
		}
	}
	return false
}

type captureEmbedder struct {
	texts []string
}

func (c *captureEmbedder) Encode(text string) ([]float32, error) {
	c.texts = append(c.texts, text)
	return encodeStubVector(text), nil
}

func (c *captureEmbedder) EncodeBatch(texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		vec, err := c.Encode(text)
		if err != nil {
			return nil, err
		}
		out[i] = vec
	}
	return out, nil
}

func (c *captureEmbedder) Close() error { return nil }
