package internal

import (
	"testing"

	"go.uber.org/zap"
)

func validBfxConfig() *BfxConfig {
	return &BfxConfig{
		ServerPort: DefaultServerPort,
		logger:     zap.NewNop(),
	}
}

func TestValidateValid(t *testing.T) {
	cfg := validBfxConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate returned error: %v", err)
	}
}

func TestServerPortLessThanValidRange(t *testing.T) {
	cfg := validBfxConfig()
	cfg.ServerPort = 78
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate returned nil error, want error for invalid serverPort value")
	}
}
