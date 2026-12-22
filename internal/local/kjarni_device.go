package local

import (
	"errors"
	"fmt"
	"strings"

	kjarni "github.com/kjarni-ai/kjarni-go"
	"github.com/spektr/searchify/internal/config"
)

// wrapKjarniLoadError turns a GPU-unavailable construct error into an
// actionable Searchify message. CPU loads and unrelated errors pass through.
// Never retries on CPU.
func wrapKjarniLoadError(device string, err error) error {
	if err == nil || device != config.EmbedDeviceGPU {
		return err
	}
	if !kjarniGPUUnavailable(err) {
		return err
	}
	return fmt.Errorf("kjarni GPU unavailable (SEARCHIFY_EMBED_DEVICE=gpu): %v; set SEARCHIFY_EMBED_DEVICE=cpu or fix GPU prerequisites", err)
}

func kjarniGPUUnavailable(err error) bool {
	var ke *kjarni.KjarniError
	if errors.As(err, &ke) && ke.Code == kjarni.ErrGpuUnavailable {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "gpu") && strings.Contains(msg, "unavailable")
}
