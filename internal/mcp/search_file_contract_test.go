package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSearchFileMCPContract(t *testing.T) {
	if serverVersion != "0.10.0" {
		t.Fatalf("serverVersion = %s", serverVersion)
	}
	const wantDescription = `Search for text within a single local file under configured roots. A double-quoted "..." span is one contiguous substring on a single line. Unquoted tokens are independent substrings (any token can hit; lines with every token rank higher).`
	if searchFileDescription != wantDescription {
		t.Fatalf("description = %q", searchFileDescription)
	}

	in := reflect.TypeOf(searchFileInput{})
	if in.NumField() != 4 {
		t.Fatalf("search_file input fields = %d", in.NumField())
	}
	wantTags := map[string]string{
		"Path":          `file path; absolute under SEARCHIFY_ROOTS, or relative resolved under roots / SEARCHIFY_PATH_BASE`,
		"Query":         `text to search for. "..." is one contiguous substring of a single line; case folding follows case_sensitive. Unquoted whitespace-separated tokens are independent substrings (not an FTS AND and not a phrase). Single quotes and backticks are not phrase marks.`,
		"Limit":         `maximum number of matches to return (default 10)`,
		"CaseSensitive": `when true, match line text exactly; when false or omitted, fold with strings.ToLower (default false)`,
	}
	wantJSON := map[string]string{
		"Path":          "path",
		"Query":         "query",
		"Limit":         "limit",
		"CaseSensitive": "case_sensitive",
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

	out := reflect.TypeOf(searchFileOutput{})
	if out.NumField() != 3 {
		t.Fatalf("search_file output fields = %d", out.NumField())
	}
	for _, name := range []string{"Count", "Results", "DurationMs"} {
		if _, ok := out.FieldByName(name); !ok {
			t.Fatalf("missing output %s", name)
		}
	}
}

func TestSearchFilePhraseMissAndErrors(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sample.txt")
	if err := os.WriteFile(path, []byte("alpha beta\nbeta alpha line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := testServer(t, "secret")
	s.cfg.Roots = []string{root}

	res, out, err := s.searchFile(context.Background(), nil, searchFileInput{
		Path:  path,
		Query: `"beta  alpha"`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res != nil && res.IsError {
		t.Fatalf("zero matches is a tool error: %s", toolText(res))
	}
	if out.Count != 0 || out.Results == nil || len(out.Results) != 0 {
		t.Fatalf("count=%d results=%#v", out.Count, out.Results)
	}
	body, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"count":0`) || !strings.Contains(string(body), `"results":[]`) {
		t.Fatalf("body = %s", body)
	}

	for _, tc := range []struct {
		query string
		text  string
	}{
		{"   ", "search failed: query is required"},
		{`""`, "search failed: query has no searchable terms"},
		{`"   "`, "search failed: query has no searchable terms"},
		{`"`, "search failed: query has no searchable terms"},
	} {
		res, _, err := s.searchFile(context.Background(), nil, searchFileInput{Path: path, Query: tc.query})
		if err != nil {
			t.Fatalf("query %q handler error: %v", tc.query, err)
		}
		if res == nil || !res.IsError || toolText(res) != tc.text {
			t.Fatalf("query %q tool error = %q, want %q", tc.query, toolText(res), tc.text)
		}
	}
}

func toolText(res *mcp.CallToolResult) string {
	if res == nil || len(res.Content) == 0 {
		return ""
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		return ""
	}
	return text.Text
}
