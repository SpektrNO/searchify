package config

import (
	"fmt"
	"os"
	"strings"
)

const (
	EnvRerankBackend      = "SEARCHIFY_RERANK_BACKEND"
	EnvRerankLocalBackend = "SEARCHIFY_RERANK_LOCAL_BACKEND"

	defaultRerankBackend      = RerankBackendAuto
	defaultRerankLocalBackend = RerankLocalProcess
)

// RerankBackend selects which rerank provider handles rerank=true.
type RerankBackend string

const (
	RerankBackendLocal      RerankBackend = "local"
	RerankBackendLangSearch RerankBackend = "langsearch"
	RerankBackendAuto       RerankBackend = "auto"
)

// RerankLocalBackend selects how local (kjarni) rerank runs.
type RerankLocalBackend string

const (
	RerankLocalProcess RerankLocalBackend = "process" // spawn short-lived `searchify rerank`
	RerankLocalONNX    RerankLocalBackend = "onnx"    // in-process kjarni (RSS risk)
)

// EffectiveRerankBackend returns auto when unset (tests / legacy Config).
func (c *Config) EffectiveRerankBackend() RerankBackend {
	if c == nil || c.RerankBackend == "" {
		return defaultRerankBackend
	}
	return c.RerankBackend
}

// EffectiveRerankLocalBackend returns process when unset.
func (c *Config) EffectiveRerankLocalBackend() RerankLocalBackend {
	if c == nil || c.RerankLocalBackend == "" {
		return defaultRerankLocalBackend
	}
	return c.RerankLocalBackend
}

// UseProcessRerank spawns a short-lived rerank worker (parent never loads ONNX).
func (c *Config) UseProcessRerank() bool {
	return c.EffectiveRerankLocalBackend() == RerankLocalProcess
}

// UseInProcessRerank runs kjarni inside this process.
func (c *Config) UseInProcessRerank() bool {
	return c.EffectiveRerankLocalBackend() == RerankLocalONNX
}

func parseRerankBackend(raw string) (RerankBackend, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return defaultRerankBackend, nil
	}
	switch RerankBackend(raw) {
	case RerankBackendLocal, RerankBackendLangSearch, RerankBackendAuto:
		return RerankBackend(raw), nil
	default:
		return "", fmt.Errorf("%s must be one of: local, langsearch, auto (got %q)", EnvRerankBackend, raw)
	}
}

func parseRerankLocalBackend(raw string) (RerankLocalBackend, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return defaultRerankLocalBackend, nil
	}
	switch RerankLocalBackend(raw) {
	case RerankLocalProcess, RerankLocalONNX:
		return RerankLocalBackend(raw), nil
	default:
		return "", fmt.Errorf("%s must be one of: process, onnx (got %q)", EnvRerankLocalBackend, raw)
	}
}

// LocalRerankAvailable is a best-effort probe: process needs a resolvable binary;
// onnx is treated as constructible without downloading models.
func LocalRerankAvailable(c *Config) bool {
	if c == nil {
		return false
	}
	switch c.EffectiveRerankLocalBackend() {
	case RerankLocalProcess:
		_, err := os.Executable()
		return err == nil
	case RerankLocalONNX:
		return true
	default:
		return false
	}
}
