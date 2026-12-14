package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/spektr/searchify/internal/config"
)

func TestFolderTreeSkipsExcludedDirsAndRespectsDepth(t *testing.T) {
	root := t.TempDir()
	keepDir := filepath.Join(root, "src")
	keepFile := filepath.Join(keepDir, "main.go")
	nested := filepath.Join(keepDir, "pkg", "util.go")
	mods := filepath.Join(root, "node_modules", "leftpad", "index.js")
	extra := filepath.Join(root, "build", "wheels", "pkg.go")
	for _, p := range []string{keepFile, nested, mods, extra} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	svc := testFolderTreeService(t, root, []string{"wheels"})
	defer svc.Close()

	result, err := svc.FolderTree(context.Background(), FolderTreeParams{
		Path:         root,
		Depth:        2,
		IncludeFiles: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Truncated {
		t.Fatalf("unexpected truncation: %+v", result)
	}
	if len(result.Tree) != 1 {
		t.Fatalf("tree roots=%d", len(result.Tree))
	}
	top := result.Tree[0]
	childNames := nodeNames(top.Children)
	if containsName(childNames, "node_modules") {
		t.Fatalf("node_modules should be skipped: %v", childNames)
	}
	build := findChild(top.Children, "build")
	if build == nil {
		t.Fatalf("build should appear; wheels child is what EXCLUDE skips: %v", childNames)
	}
	if findChild(build.Children, "wheels") != nil {
		t.Fatalf("wheels should be skipped under build: %+v", build.Children)
	}
	src := findChild(top.Children, "src")
	if src == nil {
		t.Fatalf("missing src; children=%v", childNames)
	}
	// depth=2: src children listed; pkg present but its files not expanded as grandchildren of root+2
	pkg := findChild(src.Children, "pkg")
	if pkg == nil {
		t.Fatalf("missing pkg under src: %+v", src.Children)
	}
	if len(pkg.Children) != 0 {
		t.Fatalf("pkg should not expand at depth 2: %+v", pkg.Children)
	}
	if findChild(src.Children, "main.go") == nil {
		t.Fatalf("expected main.go under src: %+v", src.Children)
	}
}

func TestFolderTreeDirsOnlyDefaultAndOutsideRoots(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := testFolderTreeService(t, root, nil)
	defer svc.Close()

	result, err := svc.FolderTree(context.Background(), FolderTreeParams{Path: root, Depth: 3})
	if err != nil {
		t.Fatal(err)
	}
	top := result.Tree[0]
	a := findChild(top.Children, "a")
	if a == nil {
		t.Fatalf("missing a: %+v", top.Children)
	}
	if findChild(a.Children, "f.txt") != nil {
		t.Fatalf("files should be omitted by default: %+v", a.Children)
	}
	if findChild(a.Children, "b") == nil {
		t.Fatalf("missing b: %+v", a.Children)
	}

	_, err = svc.FolderTree(context.Background(), FolderTreeParams{Path: filepath.Join(t.TempDir(), "nope")})
	if err == nil {
		t.Fatal("expected outside-roots error")
	}
}

func TestFolderTreeDefaultDepthAndUnlimitedCap(t *testing.T) {
	root := t.TempDir()
	// depth chain root/d1/d2/d3/d4
	cur := root
	for i := 1; i <= 4; i++ {
		cur = filepath.Join(cur, "d"+string(rune('0'+i)))
		if err := os.MkdirAll(cur, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	svc := testFolderTreeService(t, root, nil)
	defer svc.Close()

	// Depth -1 → default 3: d1,d2,d3 visible; d4 not expanded under d3
	result, err := svc.FolderTree(context.Background(), FolderTreeParams{Path: root, Depth: -1})
	if err != nil {
		t.Fatal(err)
	}
	d1 := findChild(result.Tree[0].Children, "d1")
	if d1 == nil {
		t.Fatal("missing d1")
	}
	d2 := findChild(d1.Children, "d2")
	if d2 == nil {
		t.Fatal("missing d2")
	}
	d3 := findChild(d2.Children, "d3")
	if d3 == nil {
		t.Fatal("missing d3")
	}
	if findChild(d3.Children, "d4") != nil {
		t.Fatalf("d4 should be beyond default depth 3: %+v", d3.Children)
	}

	result0, err := svc.FolderTree(context.Background(), FolderTreeParams{Path: root, Depth: 0})
	if err != nil {
		t.Fatal(err)
	}
	d1 = findChild(result0.Tree[0].Children, "d1")
	d2 = findChild(d1.Children, "d2")
	d3 = findChild(d2.Children, "d3")
	if findChild(d3.Children, "d4") == nil {
		t.Fatalf("depth 0 should include d4: %+v", d3.Children)
	}
}

func testFolderTreeService(t *testing.T, root string, excludeDirs []string) *Service {
	t.Helper()
	cfg := &config.Config{
		Roots:       []string{root},
		IndexDir:    filepath.Join(t.TempDir(), "index"),
		ExcludeDirs: excludeDirs,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func nodeNames(nodes []TreeNode) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Name
	}
	return out
}

func containsName(names []string, want string) bool {
	for _, n := range names {
		if n == want {
			return true
		}
	}
	return false
}

func findChild(nodes []TreeNode, name string) *TreeNode {
	for i := range nodes {
		if nodes[i].Name == name {
			return &nodes[i]
		}
	}
	return nil
}
