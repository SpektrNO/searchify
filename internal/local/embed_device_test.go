package local

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spektr/searchify/internal/config"
	"github.com/spektr/searchify/internal/search"
)

func TestKeywordSearchIgnoresGPUDevice(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "gpu-keyword.md")
	if err := os.WriteFile(path, []byte("keyword search still works without a GPU\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Roots:            []string{root},
		IndexDir:         filepath.Join(t.TempDir(), "index"),
		EmbedModel:       "stub",
		EmbedDevice:      config.EmbedDeviceGPU,
		SkipEmbed:        true,
		MaxFileBytes:     1024 * 1024,
		MaxExtractBytes:  1024 * 1024,
		MaxChunksPerFile: 64,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	// No embedder injected — keyword + device=gpu must not load kjarni.

	if _, err := svc.IndexPaths([]string{root}, false); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Search(SearchParams{Query: "keyword search", Mode: search.ModeKeyword, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) == 0 {
		t.Fatal("expected keyword hits with device=gpu and no GPU")
	}
}

func TestDeviceSwitchKeepsVectors(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "device.md")
	if err := os.WriteFile(path, []byte("device switch keeps existing vectors\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Roots:            []string{root},
		IndexDir:         filepath.Join(t.TempDir(), "index"),
		EmbedModel:       "stub",
		EmbedEngine:      config.EmbedEngineKjarni,
		EmbedDevice:      config.EmbedDeviceCPU,
		EmbedBackend:     config.EmbedBackendONNX,
		MaxFileBytes:     1024 * 1024,
		MaxExtractBytes:  1024 * 1024,
		MaxChunksPerFile: 64,
	}
	svc, err := NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	svc.embedForTest = &stubEmbedder{}

	if _, err := svc.IndexPaths([]string{path}, false); err != nil {
		t.Fatal(err)
	}
	before, err := svc.VectorCount()
	if err != nil {
		t.Fatal(err)
	}
	if before == 0 {
		t.Fatal("expected vectors after index")
	}

	cfg.EmbedDevice = config.EmbedDeviceGPU
	if err := svc.requireMatchingEmbedModel(); err != nil {
		t.Fatalf("device switch must not invalidate vectors: %v", err)
	}
	report, err := svc.EmbedFiles([]string{path}, EmbedOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Embedded != 0 {
		t.Fatalf("device switch must not force re-embed, got %+v", report)
	}
	after, err := svc.VectorCount()
	if err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("vector count changed %d → %d", before, after)
	}
}

func TestOllamaEmbedderIgnoresDevice(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{
		EmbedEngine: config.EmbedEngineOllama,
		EmbedURL:    "http://127.0.0.1:9",
		EmbedModel:  "nomic-embed-text",
		EmbedDevice: config.EmbedDeviceGPU,
	}
	emb, err := newEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := emb.(*ollamaEmbedder); !ok {
		t.Fatalf("want ollama embedder, got %T", emb)
	}
}
