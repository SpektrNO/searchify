package mcp

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spektr/searchify/internal/config"
	"github.com/spektr/searchify/internal/local"
	"github.com/spektr/searchify/internal/rank"
	"github.com/spektr/searchify/internal/web"
)

const (
	serverName    = "searchify"
	serverVersion = "0.12.1"
)

type Server struct {
	cfg         *config.Config
	local       *local.Service
	web         *web.Client
	rerank      *rank.Service
	mcp         *mcp.Server
	watchCancel context.CancelFunc
	watchDone   chan struct{}
}

func NewServer(cfg *config.Config) (*Server, error) {
	localSvc, err := local.NewService(cfg)
	if err != nil {
		return nil, fmt.Errorf("local index: %w", err)
	}

	webClient := web.NewClient(cfg.LangSearch)
	s := &Server{
		cfg:    cfg,
		local:  localSvc,
		web:    webClient,
		rerank: rank.NewService(cfg, webClient),
	}
	s.mcp = mcp.NewServer(&mcp.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, nil)

	s.registerTools()
	s.startWatch()
	return s, nil
}

func (s *Server) startWatch() {
	if len(s.cfg.WatchPaths) == 0 {
		return
	}
	w, err := local.NewIndexWatcher(s.cfg, s.local)
	if err != nil {
		slog.Warn("index watch disabled", "err", err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.watchCancel = cancel
	s.watchDone = make(chan struct{})
	go func() {
		defer close(s.watchDone)
		if err := w.Run(ctx); err != nil && err != context.Canceled {
			slog.Warn("index watch exited", "err", err)
		}
	}()
}

func (s *Server) RunStdio(ctx context.Context) error {
	return s.mcp.Run(ctx, &mcp.StdioTransport{})
}

func (s *Server) Local() *local.Service {
	return s.local
}

func (s *Server) Close() error {
	if s.watchCancel != nil {
		s.watchCancel()
		<-s.watchDone
		s.watchCancel = nil
	}
	if s.local == nil {
		return nil
	}
	return s.local.Close()
}

func (s *Server) registerTools() {
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "search_file",
		Description: searchFileDescription,
	}, s.searchFile)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "search_local",
		Description: searchLocalDescription,
	}, s.searchLocal)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "lookup_symbol",
		Description: "Look up code symbol definitions (name/qual_name) from the symbol index (Python, Go, TypeScript/JS, C#).",
	}, s.lookupSymbol)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "find_references",
		Description: "Find best-effort code references matching a symbol name or qual_name (Python, Go, TypeScript/JS, C#).",
	}, s.findReferences)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "search_web",
		Description: "Search the internet via LangSearch. Requires LANGSEARCH_API_KEY.",
	}, s.searchWeb)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "index_paths",
		Description: "Build or incrementally update the local keyword index for paths under allowed roots.",
	}, s.indexPaths)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "remove_paths",
		Description: "Remove files or directories from the local index (FTS + vectors). Paths need not exist on disk.",
	}, s.removePaths)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "index_prune",
		Description: "Drop index rows for files missing on disk or outside SEARCHIFY_ROOTS. Optional dry_run.",
	}, s.indexPrune)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "index_status",
		Description: "Report local index status, configured roots, and readiness.",
	}, s.indexStatus)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "list_indexed_files",
		Description: "List paths currently stored in the local index (optional prefix filter).",
	}, s.listIndexedFiles)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:         "folder_tree",
		Description:  folderTreeDescription,
		OutputSchema: folderTreeOutputSchema,
	}, s.folderTree)

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        "index_stats",
		Description: "Aggregate index stats: file/folder counts, vector chunks, total bytes, last_index_change.",
	}, s.indexStats)
}

func toolErrorResult(format string, args ...any) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: fmt.Sprintf(format, args...)},
		},
		IsError: true,
	}
}
