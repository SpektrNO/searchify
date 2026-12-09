package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSearchLocalMCPContract(t *testing.T) {
	if serverVersion != "0.11.0" {
		t.Fatalf("serverVersion = %s", serverVersion)
	}
	const wantDescription = `Hybrid local search (keyword, vector, hybrid) over the persisted index. On the keyword leg, a closed "..." is one FTS5 phrase (adjacent tokens in one chunk). Optional term_op joins unquoted tokens and phrase units with and (default) or with or. The query string is not a boolean language.`
	if searchLocalDescription != wantDescription {
		t.Fatalf("description = %q", searchLocalDescription)
	}

	in := reflect.TypeOf(searchLocalInput{})
	if in.NumField() != 8 {
		t.Fatalf("search_local input fields = %d", in.NumField())
	}
	wantTags := map[string]string{
		"Query":        `search query. A closed "..." is one FTS5 phrase (unicode61 tokens in order, nothing between them, in one chunk). Unquoted whitespace-separated tokens are separate terms joined by term_op (default and). AND, OR, NOT, and NEAR in the text are literal tokens. Single quotes and backticks are not phrase marks.`,
		"TermOp":       `keyword-leg joiner for unquoted tokens and phrase units. Values: and (default), or. Omitted or blank means and. Case-insensitive. The vector leg ignores it.`,
		"Limit":        `maximum number of results (default 10, max 50)`,
		"Mode":         `search mode: keyword, vector, or hybrid (default hybrid when vectors exist)`,
		"Rerank":       `rerank results with configured backend (local kjarni and/or LangSearch; see SEARCHIFY_RERANK_BACKEND)`,
		"SnippetMax":   `max snippet characters (default SEARCHIFY_SNIPPET_CHARS or 300, max 8000)`,
		"PathPrefixes": `optional path prefixes; rank only hits equal to or under any prefix (OR). Present-empty with paths empty yields no results`,
		"Paths":        `optional exact path allow-list (OR with path_prefixes). Present-empty with prefixes empty yields no results`,
	}
	wantJSON := map[string]string{
		"Query":        "query",
		"TermOp":       "term_op",
		"Limit":        "limit",
		"Mode":         "mode",
		"Rerank":       "rerank",
		"SnippetMax":   "snippet_max",
		"PathPrefixes": "path_prefixes",
		"Paths":        "paths",
	}
	for name, want := range wantTags {
		field, ok := in.FieldByName(name)
		if !ok {
			t.Fatalf("missing field %s", name)
		}
		if got := field.Tag.Get("jsonschema"); got != want {
			t.Fatalf("%s jsonschema = %q", name, got)
		}
		jsonName, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if jsonName != wantJSON[name] {
			t.Fatalf("%s json name = %q", name, jsonName)
		}
	}

	out := reflect.TypeOf(searchLocalOutput{})
	if out.NumField() != 4 {
		t.Fatalf("search_local output fields = %d", out.NumField())
	}
	for _, name := range []string{"Count", "Results", "DurationMs", "Timing"} {
		if _, ok := out.FieldByName(name); !ok {
			t.Fatalf("missing output %s", name)
		}
	}
}

func TestSearchLocalTermOpAndEmptyPhraseErrors(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "note.md")
	if err := os.WriteFile(path, []byte("beta alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, "secret")
	s.cfg.Roots = []string{root}
	s.Local().SetEmbedderForTest(&stubEmbedder{})
	if _, err := s.Local().IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	res, _, err := s.searchLocal(context.Background(), nil, searchLocalInput{
		Query:  "beta",
		TermOp: "not",
		Mode:   "keyword",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res == nil || !res.IsError || toolText(res) != `unknown term_op "not"` {
		t.Fatalf("term_op tool error = %q", toolText(res))
	}

	modeFirst, _, err := s.searchLocal(context.Background(), nil, searchLocalInput{
		Query:  "beta",
		TermOp: "not",
		Mode:   "nope",
	})
	if err != nil {
		t.Fatal(err)
	}
	if toolText(modeFirst) != `unknown mode "nope"` {
		t.Fatalf("mode should win over term_op, got %q", toolText(modeFirst))
	}

	for _, query := range []string{`""`, `"   "`, `"`} {
		res, _, err := s.searchLocal(context.Background(), nil, searchLocalInput{
			Query: query,
			Mode:  "keyword",
		})
		if err != nil {
			t.Fatalf("query %q: %v", query, err)
		}
		if toolText(res) != "search failed: query has no searchable terms" {
			t.Fatalf("query %q tool error = %q", query, toolText(res))
		}
	}
}

func TestRESTTermOpPhraseAndErrors(t *testing.T) {
	s := testServer(t, "secret")
	s.Local().SetEmbedderForTest(restStubEmbedder{})
	root := s.cfg.Roots[0]
	files := map[string]string{
		"adj.md":      "beta alpha\n",
		"hyphen.md":   "beta-alpha\n",
		"comma.md":    "beta, alpha\n",
		"upper.md":    "BETA ALPHA\n",
		"newline.md":  "beta\nalpha\n",
		"gap.md":      "beta xxx alpha\n",
		"reverse.md":  "alpha beta\n",
		"onlybeta.md": "beta\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Local().IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}

	phrase := restSearch(t, s, `{"query":"\"beta alpha\"","term_op":"and","mode":"keyword"}`)
	if phrase.Code != http.StatusOK {
		t.Fatalf("phrase status %d body %s", phrase.Code, phrase.Body.String())
	}
	var phraseOut searchLocalOutput
	if err := json.Unmarshal(phrase.Body.Bytes(), &phraseOut); err != nil {
		t.Fatal(err)
	}
	got := restPaths(phraseOut)
	for _, name := range []string{"adj.md", "hyphen.md", "comma.md", "upper.md", "newline.md"} {
		if _, ok := got[filepath.Join(root, name)]; !ok {
			t.Fatalf("REST phrase missed %s: %+v", name, phraseOut.Results)
		}
	}
	for _, name := range []string{"gap.md", "reverse.md"} {
		if _, ok := got[filepath.Join(root, name)]; ok {
			t.Fatalf("REST phrase hit %s", name)
		}
	}

	and := restSearch(t, s, `{"query":"beta alpha","mode":"keyword"}`)
	if and.Code != http.StatusOK {
		t.Fatalf("and status %d body %s", and.Code, and.Body.String())
	}
	var andOut searchLocalOutput
	if err := json.Unmarshal(and.Body.Bytes(), &andOut); err != nil {
		t.Fatal(err)
	}
	andPaths := restPaths(andOut)
	if _, ok := andPaths[filepath.Join(root, "gap.md")]; !ok {
		t.Fatalf("omitted term_op missed gap: %+v", andOut.Results)
	}
	if _, ok := andPaths[filepath.Join(root, "onlybeta.md")]; ok {
		t.Fatal("omitted term_op hit only-beta")
	}

	badOp := restSearch(t, s, `{"query":"beta alpha","term_op":"not","mode":"keyword"}`)
	if badOp.Code != http.StatusBadRequest || restError(t, badOp) != `unknown term_op "not"` {
		t.Fatalf("bad term_op status %d body %s", badOp.Code, badOp.Body.String())
	}

	empty := restSearch(t, s, `{"query":""}`)
	if empty.Code != http.StatusBadRequest || !strings.Contains(empty.Body.String(), "query is required") {
		t.Fatalf("empty query status %d body %s", empty.Code, empty.Body.String())
	}

	noUnits := restSearch(t, s, `{"query":"\"\"","mode":"keyword"}`)
	if noUnits.Code != http.StatusBadRequest || !strings.Contains(noUnits.Body.String(), "search failed: query has no searchable terms") {
		t.Fatalf("empty phrase status %d body %s", noUnits.Code, noUnits.Body.String())
	}

	badType := restSearch(t, s, `{"query":"beta","term_op":1}`)
	if badType.Code != http.StatusBadRequest || !strings.Contains(badType.Body.String(), "invalid JSON body") {
		t.Fatalf("term_op type status %d body %s", badType.Code, badType.Body.String())
	}

	miss := restSearch(t, s, `{"query":"\"---\"","mode":"keyword"}`)
	if miss.Code != http.StatusOK {
		t.Fatalf("empty match status %d body %s", miss.Code, miss.Body.String())
	}
	if !strings.Contains(miss.Body.String(), `"count":0`) || !strings.Contains(miss.Body.String(), `"results":[]`) {
		t.Fatalf("empty match body %s", miss.Body.String())
	}
}

func restError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body restErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Error
}

func restSearch(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/search", strings.NewReader(body))
	rec := httptest.NewRecorder()
	s.handleV1Search(rec, req)
	return rec
}

func restPaths(out searchLocalOutput) map[string]struct{} {
	paths := make(map[string]struct{}, len(out.Results))
	for _, r := range out.Results {
		paths[r.Path] = struct{}{}
	}
	return paths
}
