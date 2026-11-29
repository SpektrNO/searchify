package config

import (
	"strings"
	"testing"
)

func TestParseRerankBackend(t *testing.T) {
	t.Parallel()
	cases := []struct {
		raw  string
		want RerankBackend
	}{
		{"", RerankBackendAuto},
		{"auto", RerankBackendAuto},
		{" LOCAL ", RerankBackendLocal},
		{"LangSearch", RerankBackendLangSearch},
	}
	for _, tc := range cases {
		got, err := parseRerankBackend(tc.raw)
		if err != nil {
			t.Fatalf("parseRerankBackend(%q): %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("parseRerankBackend(%q)=%q want %q", tc.raw, got, tc.want)
		}
	}
	_, err := parseRerankBackend("cloud")
	if err == nil || !strings.Contains(err.Error(), "local, langsearch, auto") {
		t.Fatalf("expected allowed-values error, got %v", err)
	}
}

func TestParseRerankLocalBackend(t *testing.T) {
	t.Parallel()
	got, err := parseRerankLocalBackend("")
	if err != nil || got != RerankLocalProcess {
		t.Fatalf("default: got %q err=%v", got, err)
	}
	got, err = parseRerankLocalBackend("ONNX")
	if err != nil || got != RerankLocalONNX {
		t.Fatalf("onnx: got %q err=%v", got, err)
	}
	_, err = parseRerankLocalBackend("daemon")
	if err == nil || !strings.Contains(err.Error(), "process, onnx") {
		t.Fatalf("expected allowed-values error, got %v", err)
	}
}

func TestEffectiveRerankDefaults(t *testing.T) {
	t.Parallel()
	var cfg *Config
	if cfg.EffectiveRerankBackend() != RerankBackendAuto {
		t.Fatal("nil config backend")
	}
	if cfg.EffectiveRerankLocalBackend() != RerankLocalProcess {
		t.Fatal("nil config local backend")
	}
	empty := &Config{}
	if empty.EffectiveRerankBackend() != RerankBackendAuto {
		t.Fatal("empty config backend")
	}
	if !empty.UseProcessRerank() || empty.UseInProcessRerank() {
		t.Fatal("empty should use process")
	}
}
