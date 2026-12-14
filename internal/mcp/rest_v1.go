package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spektr/searchify/internal/local"
	"github.com/spektr/searchify/internal/search"
)

type restErrorBody struct {
	Error string `json:"error"`
}

type restSearchRequest struct {
	Query        string   `json:"query"`
	TermOp       string   `json:"term_op,omitempty"`
	Limit        int      `json:"limit,omitempty"`
	Mode         string   `json:"mode,omitempty"`
	Rerank       bool     `json:"rerank,omitempty"`
	SnippetMax   int      `json:"snippet_max,omitempty"`
	PathPrefixes []string `json:"path_prefixes,omitempty"`
	Paths        []string `json:"paths,omitempty"`
}

type restIndexRequest struct {
	Paths []string `json:"paths"`
	Force bool     `json:"force,omitempty"`
}

type restRemoveRequest struct {
	Paths []string `json:"paths"`
}

func (s *Server) handleV1Search(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req restSearchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		writeJSONError(w, http.StatusBadRequest, "query is required")
		return
	}

	start := time.Now()
	out, _, err := s.executeSearchLocal(r.Context(), searchLocalInput{
		Query:        req.Query,
		TermOp:       req.TermOp,
		Limit:        req.Limit,
		Mode:         req.Mode,
		Rerank:       req.Rerank,
		SnippetMax:   req.SnippetMax,
		PathPrefixes: req.PathPrefixes,
		Paths:        req.Paths,
	})
	out.DurationMs = elapsedMs(start)
	if err != nil {
		status := http.StatusInternalServerError
		if isClientSearchError(err) {
			status = http.StatusBadRequest
		}
		writeJSONError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleV1Index(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req restIndexRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "paths is required")
		return
	}

	start := time.Now()
	report, err := s.local.IndexPathsOpts(req.Paths, local.IndexPathsOptions{Context: r.Context(), Force: req.Force})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "index failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, indexPathsOutput{
		Indexed:    report.Indexed,
		Updated:    report.Updated,
		Skipped:    report.Skipped,
		Errors:     report.Errors,
		Messages:   report.Messages,
		DurationMs: elapsedMs(start),
	})
}

func (s *Server) handleV1Remove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req restRemoveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, "paths is required")
		return
	}

	start := time.Now()
	report, err := s.local.RemovePaths(req.Paths)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "remove failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, removePathsOutput{
		Removed:    report.Removed,
		Skipped:    report.Skipped,
		Errors:     report.Errors,
		Messages:   report.Messages,
		DurationMs: elapsedMs(start),
	})
}

func (s *Server) handleV1Files(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	start := time.Now()
	prefix := r.URL.Query().Get("prefix")
	paths, err := s.local.ListIndexedFiles(prefix)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "list files failed: "+err.Error())
		return
	}
	if paths == nil {
		paths = []string{}
	}
	writeJSON(w, http.StatusOK, listIndexedFilesOutput{
		Count:      len(paths),
		Paths:      paths,
		DurationMs: elapsedMs(start),
	})
}

func (s *Server) handleV1FolderTree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	start := time.Now()
	depth, err := parseFolderTreeDepthQuery(r.URL.Query().Get("depth"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid depth: "+err.Error())
		return
	}
	result, err := s.local.FolderTree(r.Context(), local.FolderTreeParams{
		Path:         r.URL.Query().Get("path"),
		Depth:        depth,
		IncludeFiles: parseFolderTreeIncludeFilesQuery(r.URL.Query().Get("include_files")),
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "folder tree failed: "+err.Error())
		return
	}
	if result.Tree == nil {
		result.Tree = []local.TreeNode{}
	}
	writeJSON(w, http.StatusOK, folderTreeOutput{
		Tree:       result.Tree,
		NodeCount:  result.NodeCount,
		Truncated:  result.Truncated,
		DurationMs: elapsedMs(start),
	})
}

func (s *Server) handleV1Stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	start := time.Now()
	stats, err := s.local.Stats()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "stats failed: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, indexStatsOutput{
		FileCount:        stats.FileCount,
		FolderCount:      stats.FolderCount,
		VectorChunkCount: stats.VectorChunkCount,
		TotalBytes:       stats.TotalBytes,
		LastIndexChange:  stats.LastIndexChange,
		DurationMs:       elapsedMs(start),
	})
}

func (s *Server) executeSearchLocal(ctx context.Context, input searchLocalInput) (searchLocalOutput, search.Mode, error) {
	mode, err := parseSearchMode(input.Mode)
	if err != nil {
		return searchLocalOutput{}, "", err
	}
	if _, err := local.NormalizeTermOp(input.TermOp); err != nil {
		return searchLocalOutput{}, "", err
	}

	if input.Rerank {
		if err := s.rerank.Preflight(); err != nil {
			return searchLocalOutput{}, "", err
		}
	}

	allow, err := s.resolveSearchPathAllow(input.PathPrefixes, input.Paths)
	if err != nil {
		return searchLocalOutput{}, "", err
	}

	outcome, err := s.local.Search(local.SearchParams{
		Query:      input.Query,
		TermOp:     input.TermOp,
		Limit:      input.Limit,
		Mode:       mode,
		SnippetMax: input.SnippetMax,
		Allow:      allow,
	})
	if err != nil {
		return searchLocalOutput{}, "", fmt.Errorf("search failed: %w", err)
	}

	results := outcome.Results
	timing := &searchLocalTiming{}
	switch outcome.Mode {
	case search.ModeKeyword:
		timing.KeywordMs = intPtr(outcome.Timing.KeywordMs)
	case search.ModeVector:
		timing.VectorMs = intPtr(outcome.Timing.VectorMs)
	case search.ModeHybrid:
		timing.KeywordMs = intPtr(outcome.Timing.KeywordMs)
		timing.VectorMs = intPtr(outcome.Timing.VectorMs)
		timing.RRFMs = intPtr(outcome.Timing.RRFMs)
	}

	if input.Rerank && len(results) > 0 {
		rerankStart := time.Now()
		results, err = rerankResults(ctx, s.rerank, input.Query, results, input.Limit)
		timing.RerankMs = intPtr(elapsedMs(rerankStart))
		if err != nil {
			return searchLocalOutput{Timing: timing}, outcome.Mode, fmt.Errorf("rerank failed: %w", err)
		}
	}

	return searchLocalOutput{
		Count:   len(results),
		Results: results,
		Timing:  timing,
	}, outcome.Mode, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, restErrorBody{Error: msg})
}

func isClientSearchError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.HasPrefix(msg, "unknown mode") ||
		strings.HasPrefix(msg, "unknown term_op") ||
		strings.Contains(msg, "query has no searchable terms") ||
		strings.Contains(msg, "LANGSEARCH_API_KEY is required") ||
		strings.Contains(msg, "rerank unavailable") ||
		strings.Contains(msg, "SEARCHIFY_RERANK_BACKEND") ||
		strings.Contains(msg, "outside allowed roots") ||
		strings.Contains(msg, "is ambiguous") ||
		strings.Contains(msg, "escapes via") ||
		strings.Contains(msg, "path is required") ||
		strings.Contains(msg, "is not allowed")
}
