package local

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
	err := wrapKjarniLoadError(config.EmbedDeviceGPU, inner)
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
	if !errors.Is(err, inner) && !errors.As(err, new(*kjarni.KjarniError)) {
		// fmt.Errorf %v does not wrap; message still includes kjarni text.
		if !strings.Contains(msg, inner.Error()) {
			t.Fatalf("kjarni message dropped: %q", msg)
		}
	}
}

func TestWrapKjarniLoadErrorWrappedTyped(t *testing.T) {
	t.Parallel()
	inner := &kjarni.KjarniError{Code: kjarni.ErrGpuUnavailable, Message: "cuda missing"}
	err := wrapKjarniLoadError(config.EmbedDeviceGPU, fmt.Errorf("create embedder: %w", inner))
	if err == nil || !strings.Contains(err.Error(), "SEARCHIFY_EMBED_DEVICE=gpu") {
		t.Fatalf("got %v", err)
	}
}

func TestWrapKjarniLoadErrorTextFallback(t *testing.T) {
	t.Parallel()
	err := wrapKjarniLoadError(config.EmbedDeviceGPU, errors.New("engine reports GPU unavailable"))
	if err == nil || !strings.Contains(err.Error(), "SEARCHIFY_EMBED_DEVICE=cpu") {
		t.Fatalf("got %v", err)
	}
}

func TestWrapKjarniLoadErrorCPUUnchanged(t *testing.T) {
	t.Parallel()
	inner := &kjarni.KjarniError{Code: kjarni.ErrGpuUnavailable, Message: "no GPU"}
	err := wrapKjarniLoadError(config.EmbedDeviceCPU, inner)
	if err != inner {
		t.Fatalf("cpu must not rewrite: %v", err)
	}
}

func TestWrapKjarniLoadErrorOtherGPUErrorUnchanged(t *testing.T) {
	t.Parallel()
	inner := errors.New("model download failed")
	err := wrapKjarniLoadError(config.EmbedDeviceGPU, inner)
	if err != inner {
		t.Fatalf("unrelated error rewritten: %v", err)
	}
}
