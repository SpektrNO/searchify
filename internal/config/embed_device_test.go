package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseEmbedDevice(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want string
	}{
		{"", EmbedDeviceCPU},
		{"   ", EmbedDeviceCPU},
		{"cpu", EmbedDeviceCPU},
		{"CPU", EmbedDeviceCPU},
		{" Cpu ", EmbedDeviceCPU},
		{"gpu", EmbedDeviceGPU},
		{"GPU", EmbedDeviceGPU},
		{" Gpu ", EmbedDeviceGPU},
	}
	for _, tc := range cases {
		got, err := ParseEmbedDevice(tc.raw)
		if err != nil {
			t.Fatalf("ParseEmbedDevice(%q): %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("ParseEmbedDevice(%q)=%q want %q", tc.raw, got, tc.want)
		}
	}
	for _, raw := range []string{"cuda", "metal", "auto", "1", "onnx"} {
		_, err := ParseEmbedDevice(raw)
		if err == nil || !strings.Contains(err.Error(), "cpu, gpu") || !strings.Contains(err.Error(), raw) {
			t.Fatalf("ParseEmbedDevice(%q): expected allowed-values error, got %v", raw, err)
		}
	}
}

func TestEffectiveEmbedDevice(t *testing.T) {
	t.Parallel()
	var cfg *Config
	if cfg.EffectiveEmbedDevice() != EmbedDeviceCPU {
		t.Fatal("nil config")
	}
	empty := &Config{}
	if empty.EffectiveEmbedDevice() != EmbedDeviceCPU {
		t.Fatal("empty config")
	}
	gpu := &Config{EmbedDevice: "GPU"}
	if gpu.EffectiveEmbedDevice() != EmbedDeviceGPU {
		t.Fatalf("got %q", gpu.EffectiveEmbedDevice())
	}
}

func TestLoadEmbedDevice(t *testing.T) {
	root := t.TempDir()
	t.Setenv(EnvRoots, root)
	t.Setenv(EnvIndexDir, filepath.Join(t.TempDir(), "index"))

	t.Setenv(EnvEmbedDevice, "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EmbedDevice != EmbedDeviceCPU || cfg.EffectiveEmbedDevice() != EmbedDeviceCPU {
		t.Fatalf("unset device: %+v", cfg.EmbedDevice)
	}

	t.Setenv(EnvEmbedDevice, "GPU")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EmbedDevice != EmbedDeviceGPU {
		t.Fatalf("GPU: got %q", cfg.EmbedDevice)
	}

	t.Setenv(EnvEmbedDevice, "cuda")
	_, err = Load()
	if err == nil || !strings.Contains(err.Error(), `SEARCHIFY_EMBED_DEVICE must be one of: cpu, gpu (got "cuda")`) {
		t.Fatalf("invalid device: %v", err)
	}

	// Ollama engine still validates device at Load.
	t.Setenv(EnvEmbedDevice, "metal")
	t.Setenv(EnvEmbedEngine, "ollama")
	t.Setenv(EnvEmbedModel, "nomic-embed-text")
	_, err = Load()
	if err == nil || !strings.Contains(err.Error(), "cpu, gpu") {
		t.Fatalf("ollama invalid device: %v", err)
	}
}

func TestLoadEmbedDeviceDoesNotNeedGPU(t *testing.T) {
	root := t.TempDir()
	t.Setenv(EnvRoots, root)
	t.Setenv(EnvIndexDir, filepath.Join(t.TempDir(), "index"))
	t.Setenv(EnvEmbedDevice, "gpu")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EffectiveEmbedDevice() != EmbedDeviceGPU {
		t.Fatalf("got %q", cfg.EffectiveEmbedDevice())
	}
}
