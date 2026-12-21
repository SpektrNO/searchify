package rank

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	kjarni "github.com/kjarni-ai/kjarni-go"
	"github.com/spektr/searchify/internal/config"
)

func TestWrapKjarniLoadErrorGPUUnavailable(t *testing.T) {
	t.Parallel()
	inner := &kjarni.KjarniError{Code: kjarni.ErrGpuUnavailable, Message: "no GPU device"}
	err := WrapKjarniLoadError(config.EmbedDeviceGPU, inner)
	if err == nil {
		t.Fatal("expected wrap")
	}
	msg := err.Error()
	for _, token := range []string{
		"SEARCHIFY_EMBED_DEVICE=gpu",
		"GPU unavailable",
		"no GPU device",
		"SEARCHIFY_EMBED_DEVICE=cpu",
	} {
		if !strings.Contains(msg, token) {
			t.Fatalf("missing %q in %q", token, msg)
		}
	}
}

func TestWrapKjarniLoadErrorWrappedTyped(t *testing.T) {
	t.Parallel()
	inner := &kjarni.KjarniError{Code: kjarni.ErrGpuUnavailable, Message: "cuda missing"}
	err := WrapKjarniLoadError(config.EmbedDeviceGPU, fmt.Errorf("load model: %w", inner))
	if err == nil || !strings.Contains(err.Error(), "SEARCHIFY_EMBED_DEVICE=gpu") {
		t.Fatalf("got %v", err)
	}
}

func TestWrapKjarniLoadErrorCPUUnchanged(t *testing.T) {
	t.Parallel()
	inner := errors.New("boom")
	if WrapKjarniLoadError(config.EmbedDeviceCPU, inner) != inner {
		t.Fatal("cpu rewrite")
	}
}

func TestRerankWorkerOverridesCanonicalDevice(t *testing.T) {
	t.Setenv(config.EnvEmbedDevice, "Gpu")
	overrides, err := rerankWorkerOverrides()
	if err != nil {
		t.Fatal(err)
	}
	if overrides[config.EnvEmbedDevice] != config.EmbedDeviceGPU {
		t.Fatalf("device=%q", overrides[config.EnvEmbedDevice])
	}
	if overrides["SEARCHIFY_RERANK_LOCAL_BACKEND"] != "onnx" {
		t.Fatalf("backend override lost: %#v", overrides)
	}

	t.Setenv(config.EnvEmbedDevice, "")
	overrides, err = rerankWorkerOverrides()
	if err != nil {
		t.Fatal(err)
	}
	if overrides[config.EnvEmbedDevice] != config.EmbedDeviceCPU {
		t.Fatalf("default device=%q", overrides[config.EnvEmbedDevice])
	}

	env := environWith(overrides)
	foundDevice, foundBackend := false, false
	for _, e := range env {
		if e == config.EnvEmbedDevice+"=cpu" {
			foundDevice = true
		}
		if e == "SEARCHIFY_RERANK_LOCAL_BACKEND=onnx" {
			foundBackend = true
		}
	}
	if !foundDevice || !foundBackend {
		t.Fatalf("child env missing overrides: device=%v backend=%v", foundDevice, foundBackend)
	}

	t.Setenv(config.EnvEmbedDevice, "cuda")
	if _, err := rerankWorkerOverrides(); err == nil || !strings.Contains(err.Error(), "cpu, gpu") {
		t.Fatalf("invalid device: %v", err)
	}
}

func TestNewServiceEmbedDeviceDefault(t *testing.T) {
	t.Parallel()
	svc := NewService(&config.Config{}, nil)
	if svc.EmbedDevice != config.EmbedDeviceCPU {
		t.Fatalf("got %q", svc.EmbedDevice)
	}
	svc = NewService(&config.Config{EmbedDevice: "GPU"}, nil)
	if svc.EmbedDevice != config.EmbedDeviceGPU {
		t.Fatalf("got %q", svc.EmbedDevice)
	}
}
