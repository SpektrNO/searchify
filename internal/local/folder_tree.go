package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	defaultFolderTreeDepth = 3
	maxFolderTreeDepth     = 20
	maxFolderTreeNodes     = 5000
)

// FolderTreeParams controls an on-disk nested directory listing under SEARCHIFY_ROOTS.
type FolderTreeParams struct {
	Path         string // optional; empty = all configured roots
	Depth        int    // omitted/negative → default 3; 0 → unlimited up to maxFolderTreeDepth
	IncludeFiles bool   // when false, directories only
}

// TreeNode is one directory or file in a folder tree response.
type TreeNode struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	Type     string     `json:"type"` // "dir" or "file"
	Children []TreeNode `json:"children,omitempty"`
}

// FolderTreeResult is a nested on-disk tree (not index inventory).
type FolderTreeResult struct {
	Tree      []TreeNode `json:"tree"`
	NodeCount int        `json:"node_count"`
	Truncated bool       `json:"truncated"`
}

// FolderTree walks the filesystem under allowed roots, applying SkipPath / SkipFile.
func (s *Service) FolderTree(ctx context.Context, params FolderTreeParams) (FolderTreeResult, error) {
	depthLimit := params.Depth
	if depthLimit < 0 {
		depthLimit = defaultFolderTreeDepth
	}
	if depthLimit == 0 {
		depthLimit = maxFolderTreeDepth
	}
	if depthLimit > maxFolderTreeDepth {
		depthLimit = maxFolderTreeDepth
	}

	starts, err := s.folderTreeStarts(params.Path)
	if err != nil {
		return FolderTreeResult{}, err
	}

	state := &folderTreeState{maxNodes: maxFolderTreeNodes}
	out := make([]TreeNode, 0, len(starts))
	for _, start := range starts {
		if err := ctx.Err(); err != nil {
			return FolderTreeResult{}, err
		}
		if state.truncated {
			break
		}
		node, ok := s.buildTreeNode(ctx, start, depthLimit, params.IncludeFiles, state)
		if !ok {
			continue
		}
		out = append(out, node)
	}

	return FolderTreeResult{
		Tree:      out,
		NodeCount: state.count,
		Truncated: state.truncated,
	}, nil
}

func (s *Service) folderTreeStarts(path string) ([]string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		if len(s.cfg.Roots) == 0 {
			return nil, fmt.Errorf("no SEARCHIFY_ROOTS configured")
		}
		starts := make([]string, 0, len(s.cfg.Roots))
		for _, root := range s.cfg.Roots {
			abs, err := s.cfg.AllowedPath(root)
			if err != nil {
				return nil, err
			}
			starts = append(starts, abs)
		}
		return starts, nil
	}
	abs, err := s.cfg.AllowedPath(path)
	if err != nil {
		return nil, err
	}
	return []string{abs}, nil
}

type folderTreeState struct {
	count     int
	maxNodes  int
	truncated bool
}

func (st *folderTreeState) take() bool {
	if st.truncated {
		return false
	}
	if st.count >= st.maxNodes {
		st.truncated = true
		return false
	}
	st.count++
	return true
}

func (s *Service) buildTreeNode(ctx context.Context, path string, depthLeft int, includeFiles bool, state *folderTreeState) (TreeNode, bool) {
	if !state.take() {
		return TreeNode{}, false
	}

	info, err := os.Lstat(path)
	if err != nil {
		state.count-- // undo reservation for missing/unreadable
		return TreeNode{}, false
	}

	name := filepath.Base(path)
	if info.Mode()&os.ModeSymlink != 0 {
		// Do not follow symlinks; surface as file leaf to avoid cycles.
		return TreeNode{Name: name, Path: path, Type: "file"}, true
	}

	if !info.IsDir() {
		if !includeFiles || s.cfg.SkipFile(path) {
			state.count--
			return TreeNode{}, false
		}
		return TreeNode{Name: name, Path: path, Type: "file"}, true
	}

	node := TreeNode{Name: name, Path: path, Type: "dir"}
	if depthLeft <= 0 {
		return node, true
	}

	children, truncatedWalk := s.readTreeChildren(ctx, path, depthLeft-1, includeFiles, state)
	node.Children = children
	if truncatedWalk {
		state.truncated = true
	}
	return node, true
}

func (s *Service) readTreeChildren(ctx context.Context, dir string, depthLeft int, includeFiles bool, state *folderTreeState) ([]TreeNode, bool) {
	type pending struct {
		path  string
		isDir bool
		name  string
	}
	var entries []pending
	err := walkDirectories(ctx, dir, func(path string, d os.DirEntry) error {
		if state.truncated {
			return context.Canceled
		}
		name := d.Name()
		if name == "." || name == ".." {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if includeFiles {
				entries = append(entries, pending{path: path, isDir: false, name: name})
			}
			return nil
		}
		if d.IsDir() {
			if s.cfg.SkipPath(path) {
				return nil
			}
			entries = append(entries, pending{path: path, isDir: true, name: name})
			return nil
		}
		if !includeFiles || s.cfg.SkipFile(path) || !d.Type().IsRegular() {
			return nil
		}
		entries = append(entries, pending{path: path, isDir: false, name: name})
		return nil
	})
	if err != nil && err != context.Canceled && ctx.Err() == nil {
		return nil, false
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].isDir != entries[j].isDir {
			return entries[i].isDir
		}
		return entries[i].name < entries[j].name
	})

	out := make([]TreeNode, 0, len(entries))
	for _, e := range entries {
		if state.truncated || ctx.Err() != nil {
			return out, true
		}
		if e.isDir {
			child, ok := s.buildTreeNode(ctx, e.path, depthLeft, includeFiles, state)
			if ok {
				out = append(out, child)
			}
			continue
		}
		if !state.take() {
			return out, true
		}
		out = append(out, TreeNode{Name: e.name, Path: e.path, Type: "file"})
	}
	return out, state.truncated
}
