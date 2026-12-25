package internal

import (
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func validBfxConfig() *BfxConfig {
	cfg := DefaultConfig()
	cfg.logger = zap.NewNop()
	return cfg
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.ServerPort != DefaultServerPort || cfg.Root != DefaultRoot() ||
		cfg.MaxUploadBytes != DefaultMaxUploadBytes ||
		cfg.AdvertiseHost != DefaultAdvertiseHost ||
		cfg.RateLimitPerMinute != DefaultRateLimitPerMinute {
		t.Fatalf("DefaultConfig = %+v, want all defaults", cfg)
	}
	if !strings.HasSuffix(cfg.Root, filepath.Join("bfx", "data")) {
		t.Errorf("Root = %q, want suffix %q", cfg.Root, filepath.Join("bfx", "data"))
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("DefaultConfig Validate returned error: %v", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*BfxConfig)
		wantErr bool
	}{
		{name: "valid", wantErr: false},
		{name: "port too low", mutate: func(c *BfxConfig) { c.ServerPort = 78 }, wantErr: true},
		{name: "empty root", mutate: func(c *BfxConfig) { c.Root = "" }, wantErr: true},
		{
			name:    "zero max upload bytes",
			mutate:  func(c *BfxConfig) { c.MaxUploadBytes = 0 },
			wantErr: true,
		},
		{
			name:    "negative max upload bytes",
			mutate:  func(c *BfxConfig) { c.MaxUploadBytes = -1 },
			wantErr: true,
		},
		{
			name:    "negative rate limit",
			mutate:  func(c *BfxConfig) { c.RateLimitPerMinute = -1 },
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validBfxConfig()
			if tt.mutate != nil {
				tt.mutate(cfg)
			}
			err := cfg.Validate()
			if tt.wantErr && err == nil {
				t.Fatal("Validate returned nil error, want error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("Validate returned error: %v", err)
			}
		})
	}
}
