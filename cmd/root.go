package cmd

import (
	internal "bfx/internal"
	"bfx/internal/server"
	"fmt"

	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

func NewRootCmd(l *zap.Logger) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "bfx [--serverPort S]",
		Short: "bfx: Browser File Exchange",
		Long:  "bfx allows you to seamlessly transfer your files between you laptop and phone via browser over LAN",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := buildConfigFrom(cmd, l)
			if err != nil {
				return fmt.Errorf("could not build config, %w", err)
			}

			return server.RunServer(cmd.Context(), cfg)
		},
	}

	rootCmd.Flags().
		Uint16P("serverPort", "P", internal.DefaultServerPort, "server port to listen on > 1023, < 65536")
	rootCmd.Flags().
		Int("rateLimitPerMinute", internal.DefaultRateLimitPerMinute, "API requests per minute per session or IP, 0 disables")

	return rootCmd
}

func buildConfigFrom(cmd *cobra.Command, l *zap.Logger) (*internal.BfxConfig, error) {
	port, err := cmd.Flags().GetUint16("serverPort")
	if err != nil {
		return nil, err
	}

	rateLimit, err := cmd.Flags().GetInt("rateLimitPerMinute")
	if err != nil {
		return nil, err
	}

	cfg := internal.DefaultConfig()
	cfg.ServerPort = port
	cfg.RateLimitPerMinute = rateLimit

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	cfg.SetLogger(l)

	return cfg, nil
}
