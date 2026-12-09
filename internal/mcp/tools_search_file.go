package mcp

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spektr/searchify/internal/file"
	"github.com/spektr/searchify/internal/search"
)

const searchFileDescription = `Search for text within a single local file under configured roots. A double-quoted "..." span is one contiguous substring on a single line. Unquoted tokens are independent substrings (any token can hit; lines with every token rank higher).`

type searchFileInput struct {
	Path          string `json:"path" jsonschema:"file path; absolute under SEARCHIFY_ROOTS, or relative resolved under roots / SEARCHIFY_PATH_BASE"`
	Query         string `json:"query" jsonschema:"text to search for. \"...\" is one contiguous substring of a single line; case folding follows case_sensitive. Unquoted whitespace-separated tokens are independent substrings (not an FTS AND and not a phrase). Single quotes and backticks are not phrase marks."`
	Limit         int    `json:"limit,omitempty" jsonschema:"maximum number of matches to return (default 10)"`
	CaseSensitive bool   `json:"case_sensitive,omitempty" jsonschema:"when true, match line text exactly; when false or omitted, fold with strings.ToLower (default false)"`
}

type searchFileOutput struct {
	Count      int             `json:"count"`
	Results    []search.Result `json:"results"`
	DurationMs int             `json:"duration_ms"`
}

func (s *Server) searchFile(ctx context.Context, req *mcp.CallToolRequest, input searchFileInput) (*mcp.CallToolResult, searchFileOutput, error) {
	_ = ctx
	_ = req
	start := time.Now()

	allowed, err := s.cfg.AllowedPath(input.Path)
	if err != nil {
		return toolErrorResult("access denied: %v", err), searchFileOutput{DurationMs: elapsedMs(start)}, nil
	}

	results, err := file.Search(allowed, file.SearchOptions{
		Query:          input.Query,
		Limit:          input.Limit,
		CaseSensitive:  input.CaseSensitive,
		OCREnabled:     s.cfg.OCREnabled,
		OCRLang:        s.cfg.OCRLang,
		ExtractTimeout: s.cfg.ExtractTimeout,
	})
	if err != nil {
		return toolErrorResult("search failed: %v", err), searchFileOutput{DurationMs: elapsedMs(start)}, nil
	}

	duration := elapsedMs(start)
	logToolTiming("search_file", duration)
	return nil, searchFileOutput{
		Count:      len(results),
		Results:    results,
		DurationMs: duration,
	}, nil
}
