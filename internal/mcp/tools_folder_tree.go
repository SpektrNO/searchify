package mcp

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spektr/searchify/internal/local"
)

const folderTreeDescription = `Return an on-disk nested directory tree under SEARCHIFY_ROOTS (folders by default; optional files). Respects walk excludes (node_modules, SEARCHIFY_EXCLUDE_*). Distinct from list_indexed_files, which is flat index inventory only.`

// folderTreeOutputSchema is explicit: inferred schemas cannot express recursive
// TreeNode children, and typing Tree as any emitted invalid "tree": true which
// breaks strict clients' tools/list validation.
var folderTreeOutputSchema = json.RawMessage(`{
  "type": "object",
  "additionalProperties": false,
  "required": ["tree", "node_count", "truncated", "duration_ms"],
  "properties": {
    "tree": {
      "type": "array",
      "items": { "$ref": "#/$defs/tree_node" }
    },
    "node_count": { "type": "integer" },
    "truncated": { "type": "boolean" },
    "duration_ms": { "type": "integer" }
  },
  "$defs": {
    "tree_node": {
      "type": "object",
      "additionalProperties": false,
      "required": ["name", "path", "type"],
      "properties": {
        "name": { "type": "string" },
        "path": { "type": "string" },
        "type": { "type": "string" },
        "children": {
          "type": "array",
          "items": { "$ref": "#/$defs/tree_node" }
        }
      }
    }
  }
}`)

type folderTreeInput struct {
	Path         string `json:"path,omitempty" jsonschema:"optional absolute or relative path under SEARCHIFY_ROOTS; omit to list all roots"`
	Depth        *int   `json:"depth,omitempty" jsonschema:"max descendant levels from the start path (default 3); 0 means unlimited up to a hard ceiling"`
	IncludeFiles bool   `json:"include_files,omitempty" jsonschema:"when true, include regular files; default false (directories only)"`
}

type folderTreeOutput struct {
	Tree       []local.TreeNode `json:"tree"`
	NodeCount  int              `json:"node_count"`
	Truncated  bool             `json:"truncated"`
	DurationMs int              `json:"duration_ms"`
}

func (s *Server) folderTree(ctx context.Context, req *mcp.CallToolRequest, input folderTreeInput) (*mcp.CallToolResult, folderTreeOutput, error) {
	_ = req
	start := time.Now()

	depth := -1
	if input.Depth != nil {
		depth = *input.Depth
	}

	result, err := s.local.FolderTree(ctx, local.FolderTreeParams{
		Path:         input.Path,
		Depth:        depth,
		IncludeFiles: input.IncludeFiles,
	})
	if err != nil {
		return toolErrorResult("folder tree failed: %v", err), folderTreeOutput{DurationMs: elapsedMs(start)}, nil
	}
	if result.Tree == nil {
		result.Tree = []local.TreeNode{}
	}

	duration := elapsedMs(start)
	logToolTiming("folder_tree", duration)
	return nil, folderTreeOutput{
		Tree:       result.Tree,
		NodeCount:  result.NodeCount,
		Truncated:  result.Truncated,
		DurationMs: duration,
	}, nil
}

func parseFolderTreeDepthQuery(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return -1, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func parseFolderTreeIncludeFilesQuery(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}
