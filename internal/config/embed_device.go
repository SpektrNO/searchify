package config

import (
	"fmt"
	"strings"
)

const (
	EmbedDeviceCPU = "cpu"
	EmbedDeviceGPU = "gpu"
)

// ParseEmbedDevice validates SEARCHIFY_EMBED_DEVICE.
// Empty / whitespace → cpu. Values are trim + case-insensitive.
// Anything other than cpu or gpu fails; kjarni must not see a raw alias.
func ParseEmbedDevice(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return EmbedDeviceCPU, nil
	}
	switch s {
	case EmbedDeviceCPU, EmbedDeviceGPU:
		return s, nil
	default:
		return "", fmt.Errorf("%s must be one of: cpu, gpu (got %q)", EnvEmbedDevice, strings.TrimSpace(raw))
	}
}

// EffectiveEmbedDevice returns cpu when unset (tests / legacy Config).
// Known cpu/gpu values are canonicalized so kjarni never receives "GPU".
func (c *Config) EffectiveEmbedDevice() string {
	if c == nil {
		return EmbedDeviceCPU
	}
	device, err := ParseEmbedDevice(c.EmbedDevice)
	if err != nil || device == "" {
		return EmbedDeviceCPU
	}
	return device
}
