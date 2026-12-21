package main

import (
	"os"
	"strings"
	"testing"

	"github.com/spektr/searchify/internal/config"
)

func TestRerankDeviceParseWithoutRoots(t *testing.T) {
	t.Setenv(config.EnvRoots, "")
	t.Setenv(config.EnvEmbedDevice, "GPU")
	device, err := config.ParseEmbedDevice(os.Getenv(config.EnvEmbedDevice))
	if err != nil {
		t.Fatal(err)
	}
	if device != config.EmbedDeviceGPU {
		t.Fatalf("got %q", device)
	}

	t.Setenv(config.EnvEmbedDevice, "cuda")
	_, err = config.ParseEmbedDevice(os.Getenv(config.EnvEmbedDevice))
	if err == nil || !strings.Contains(err.Error(), "cpu, gpu") {
		t.Fatalf("got %v", err)
	}

	// Confirm Load still requires roots; rerank must not call Load.
	if _, err := config.Load(); err == nil {
		t.Fatal("Load should still require SEARCHIFY_ROOTS")
	}
}
