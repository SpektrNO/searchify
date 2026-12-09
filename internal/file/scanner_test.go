package file

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spektr/searchify/internal/search"
)

const phraseSample = "alpha beta\nbeta alpha line\nalpha x beta\nbeta\n"

func TestSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	content := "alpha line\nbeta alpha line\nnothing here\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	results, err := Search(path, SearchOptions{Query: "alpha beta", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].Line != 2 {
		t.Fatalf("expected best match on line 2, got line %d", results[0].Line)
	}
}

func TestParseUnits(t *testing.T) {
	tests := []struct {
		query string
		want  []string
	}{
		{`"beta alpha"`, []string{"beta alpha"}},
		{`"beta  alpha"`, []string{"beta  alpha"}},
		{`beta  alpha`, []string{"beta", "alpha"}},
		{`"foo"bar`, []string{"foo", "bar"}},
		{`foo"bar baz"`, []string{`foo"bar`, "baz"}},
		{`"foo\"bar"`, []string{`foo\`, "bar"}},
		{`'beta alpha'`, []string{"beta", "alpha"}},
		{"`beta alpha`", []string{"beta", "alpha"}},
		{`"beta alpha`, []string{"beta", "alpha"}},
		{`""`, nil},
		{`"   "`, nil},
		{`"`, nil},
		{`beta "" alpha`, []string{"beta", "alpha"}},
		{`" beta "`, []string{" beta "}},
		{`"beta""alpha"`, []string{"beta", "alpha"}},
		{"\"beta\nalpha\"", []string{"beta\nalpha"}},
		{"\u201cbeta alpha\u201d", []string{"\u201cbeta", "alpha\u201d"}},
		{"beta\u00a0alpha", []string{"beta", "alpha"}},
	}
	for _, tc := range tests {
		got := parseUnits(tc.query)
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("parseUnits(%q)\n got %#v\nwant %#v", tc.query, got, tc.want)
		}
	}
}

func TestSearchFilePhrase(t *testing.T) {
	path := writeText(t, "sample.txt", phraseSample)
	unquoted := []string{"alpha beta", "beta alpha line", "alpha x beta", "beta"}

	t.Run("unquoted any token", func(t *testing.T) {
		got := mustSearch(t, path, SearchOptions{Query: "alpha beta"})
		assertSnippets(t, got, unquoted)
		if got[0].Score != 4 || got[len(got)-1].Score != 1 {
			t.Fatalf("scores = %v, %v; want both-token +2 then single token", got[0].Score, got[len(got)-1].Score)
		}
		if got[0].Line != 1 || got[3].Line != 4 {
			t.Fatalf("lines = %d..%d", got[0].Line, got[3].Line)
		}
		assertFileHitShape(t, got[0])
	})

	t.Run("unquoted two spaces", func(t *testing.T) {
		got := mustSearch(t, path, SearchOptions{Query: "beta  alpha"})
		assertSnippets(t, got, unquoted)
	})

	t.Run("phrase", func(t *testing.T) {
		for _, q := range []string{`"beta alpha"`, `"Beta Alpha"`} {
			got := mustSearch(t, path, SearchOptions{Query: q})
			assertSnippets(t, got, []string{"beta alpha line"})
			if got[0].Score != 3 {
				t.Fatalf("query %q score = %v, want 3", q, got[0].Score)
			}
		}
		exact := mustSearch(t, path, SearchOptions{Query: `"beta alpha"`, CaseSensitive: true})
		assertSnippets(t, exact, []string{"beta alpha line"})
		miss := mustSearch(t, path, SearchOptions{Query: `"Beta Alpha"`, CaseSensitive: true})
		if len(miss) != 0 {
			t.Fatalf("case-sensitive phrase hits: %#v", snippets(miss))
		}
	})

	t.Run("reversed and spaced phrase", func(t *testing.T) {
		got := mustSearch(t, path, SearchOptions{Query: `"alpha beta"`})
		assertSnippets(t, got, []string{"alpha beta"})
		spaced := mustSearch(t, path, SearchOptions{Query: `"beta  alpha"`})
		if len(spaced) != 0 {
			t.Fatalf("two-space phrase hits: %#v", snippets(spaced))
		}
	})

	t.Run("phrase plus token", func(t *testing.T) {
		got := mustSearch(t, path, SearchOptions{Query: `"beta alpha" beta`})
		assertSnippets(t, got, []string{"beta alpha line", "alpha beta", "alpha x beta", "beta"})
		if got[0].Score != 4 || got[1].Score != 1 {
			t.Fatalf("scores = %v, %v", got[0].Score, got[1].Score)
		}
	})

	t.Run("single quotes and unclosed", func(t *testing.T) {
		for _, q := range []string{`'beta alpha'`, `"beta alpha`} {
			got := mustSearch(t, path, SearchOptions{Query: q})
			assertSnippets(t, got, unquoted)
		}
	})

	t.Run("adjacent and in-between", func(t *testing.T) {
		other := writeText(t, "split.txt", "beta\nalpha\nbeta x alpha\n")
		got := mustSearch(t, other, SearchOptions{Query: `"beta alpha"`})
		if len(got) != 0 {
			t.Fatalf("phrase crossed lines: %#v", snippets(got))
		}
	})

	t.Run("newline inside phrase", func(t *testing.T) {
		got := mustSearch(t, path, SearchOptions{Query: "\"beta\nalpha\""})
		if len(got) != 0 {
			t.Fatalf("newline needle hits: %#v", snippets(got))
		}
	})

	t.Run("glued phrase and token", func(t *testing.T) {
		glued := writeText(t, "glued.txt", "foo\nbar\nfoo bar\n")
		got := mustSearch(t, glued, SearchOptions{Query: `"foo"bar`})
		assertSnippets(t, got, []string{"foo bar", "foo", "bar"})
	})

	t.Run("quote inside token", func(t *testing.T) {
		inner := writeText(t, "inner.txt", "foo\"bar\nbaz\nfoo bar\nfoo\"bar baz\n")
		got := mustSearch(t, inner, SearchOptions{Query: `foo"bar baz"`})
		assertSnippets(t, got, []string{"foo\"bar baz", "foo\"bar", "baz"})
	})

	t.Run("no escape", func(t *testing.T) {
		esc := writeText(t, "esc.txt", "foo\\\nbar\nfoo\\ bar\n")
		got := mustSearch(t, esc, SearchOptions{Query: `"foo\"bar"`})
		assertSnippets(t, got, []string{"foo\\ bar", "foo\\", "bar"})
	})

	t.Run("literal substring", func(t *testing.T) {
		lit := writeText(t, "lit.txt", "alphanumeric\n")
		got := mustSearch(t, lit, SearchOptions{Query: "alpha"})
		assertSnippets(t, got, []string{"alphanumeric"})
	})

	t.Run("exact case line", func(t *testing.T) {
		cased := writeText(t, "case.txt", "beta alpha line\nBeta Alpha line\n")
		folded := mustSearch(t, cased, SearchOptions{Query: `"Beta Alpha"`})
		assertSnippets(t, folded, []string{"beta alpha line", "Beta Alpha line"})
		explicit := mustSearch(t, cased, SearchOptions{Query: `"Beta Alpha"`, CaseSensitive: false})
		assertSnippets(t, explicit, []string{"beta alpha line", "Beta Alpha line"})
		exact := mustSearch(t, cased, SearchOptions{Query: `"Beta Alpha"`, CaseSensitive: true})
		assertSnippets(t, exact, []string{"Beta Alpha line"})
	})
}

func TestSearchFilePhraseErrors(t *testing.T) {
	path := writeText(t, "sample.txt", phraseSample)
	if _, err := Search(path, SearchOptions{Query: "   "}); err == nil || err.Error() != "query is required" {
		t.Fatalf("whitespace query: %v", err)
	}
	for _, q := range []string{`""`, `"   "`, `"`} {
		_, err := Search(path, SearchOptions{Query: q})
		if err == nil || err.Error() != "query has no searchable terms" {
			t.Fatalf("query %q: %v", q, err)
		}
	}
}

func TestSearchFilePhraseHTML(t *testing.T) {
	hitPath := writeText(t, "hit.html", `<p>beta alpha</p>`)
	hit := mustSearch(t, hitPath, SearchOptions{Query: `"beta alpha"`})
	if len(hit) != 1 || !strings.Contains(hit[0].Snippet, "beta alpha") {
		t.Fatalf("html phrase: %#v", snippets(hit))
	}
	if hit[0].Page != 0 {
		t.Fatalf("page = %d", hit[0].Page)
	}

	missPath := writeText(t, "miss.html", `<p>beta</p><p>alpha</p>`)
	miss := mustSearch(t, missPath, SearchOptions{Query: `"beta alpha"`})
	if len(miss) != 0 {
		t.Fatalf("html split tags: %#v", snippets(miss))
	}
}

func writeText(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustSearch(t *testing.T, path string, opts SearchOptions) []search.Result {
	t.Helper()
	results, err := Search(path, opts)
	if err != nil {
		t.Fatalf("query %q: %v", opts.Query, err)
	}
	if results == nil {
		t.Fatalf("query %q: nil results", opts.Query)
	}
	return results
}

func snippets(results []search.Result) []string {
	out := make([]string, len(results))
	for i, r := range results {
		out[i] = r.Snippet
	}
	return out
}

func assertSnippets(t *testing.T, got []search.Result, want []string) {
	t.Helper()
	if !reflect.DeepEqual(snippets(got), want) {
		t.Fatalf("snippets\n got %#v\nwant %#v", snippets(got), want)
	}
}

func assertFileHitShape(t *testing.T, hit search.Result) {
	t.Helper()
	if hit.Source != "file" || hit.Page != 0 || hit.KeywordScore != nil || hit.VectorScore != nil {
		t.Fatalf("hit shape: %+v", hit)
	}
}
