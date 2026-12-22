package config

import (
	"fmt"

	"go.uber.org/zap"
)

const (
	DefaultServerPort uint16 = 8080
)

type BfxConfig struct {
	ServerPort uint16
	logger     *zap.Logger
}

func (b BfxConfig) Validate() error {
	if b.ServerPort < 1023 {
		return fmt.Errorf("serverPort is out of valid range")
	}
	return nil
}

func (b *BfxConfig) SetLogger(l *zap.Logger) {
	if l != nil {
		b.logger = l
	} else {
		b.logger = zap.NewNop()
	}
}
