package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spektr/searchify/internal/config"
)

func TestToolsListOutputSchemas(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Roots:        []string{root},
		IndexDir:     filepath.Join(t.TempDir(), "idx"),
		EmbedModel:   "stub",
		SkipEmbed:    true,
		EmbedBackend: config.EmbedBackendNone,
		HTTPToken:    "secret",
	}
	s, err := NewServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ct, st := mcp.NewInMemoryTransports()
	errCh := make(chan error, 1)
	go func() { errCh <- s.mcp.Run(context.Background(), st) }()

	client := mcp.NewClient(&mcp.Implementation{Name: "probe", Version: "0"}, nil)
	session, err := client.Connect(context.Background(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	res, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) == 0 {
		t.Fatal("no tools")
	}

	var problems []string
	for _, tool := range res.Tools {
		raw, _ := json.Marshal(tool.OutputSchema)
		t.Logf("%s outputSchema=%s", tool.Name, raw)
		if tool.OutputSchema == nil {
			problems = append(problems, tool.Name+": missing outputSchema")
			continue
		}
		m, ok := tool.OutputSchema.(map[string]any)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: outputSchema not map (%T)", tool.Name, tool.OutputSchema))
			continue
		}
		if m["type"] != "object" {
			problems = append(problems, fmt.Sprintf("%s: type=%v want object", tool.Name, m["type"]))
		}
		props, _ := m["properties"].(map[string]any)
		if props == nil {
			problems = append(problems, tool.Name+": missing properties")
			continue
		}
		for name, schema := range props {
			// Reject boolean schemas (e.g. "tree": true from interface{} inference).
			if _, isBool := schema.(bool); isBool {
				problems = append(problems, fmt.Sprintf("%s.%s: boolean schema %v (need typed object)", tool.Name, name, schema))
				continue
			}
			ps, ok := schema.(map[string]any)
			if !ok {
				problems = append(problems, fmt.Sprintf("%s.%s: not object schema (%T)", tool.Name, name, schema))
				continue
			}
			if _, hasType := ps["type"]; !hasType {
				if _, hasRef := ps["$ref"]; !hasRef {
					if _, hasAny := ps["anyOf"]; !hasAny {
						problems = append(problems, fmt.Sprintf("%s.%s: no type/ref/anyOf: %v", tool.Name, name, ps))
					}
				}
			}
		}
		if tool.Name == "folder_tree" {
			tree, _ := props["tree"].(map[string]any)
			if tree == nil || tree["type"] != "array" {
				problems = append(problems, "folder_tree.tree must be type=array")
			}
		}
	}
	if len(problems) > 0 {
		t.Fatalf("schema problems:\n%s", problems)
	}
}
