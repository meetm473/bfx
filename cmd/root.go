package cmd

import (
	"bfx/internal/config"
	"bfx/internal/server"
	"fmt"

	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

func NewRootCmd(logger *zap.Logger) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:   "bfx [--serverPort S]",
		Short: "bfx: Browser File Exchange",
		Long:  "bfx allows you to seamlessly transfer your files between you laptop and phone via browser over LAN",
		RunE: func(cmd *cobra.Command, args []string) error {
			// build the bfxConfig and then execute the http server
			cfg, err := buildConfigFrom(cmd, logger)
			if err != nil {
				return fmt.Errorf("Could not build config, %w", err)
			}

			return server.RunHttpServer(cfg, cmd.Context())
		},
	}

	rootCmd.Flags().
		Uint16P("serverPort", "P", config.DefaultServerPort, "server port to listen on > 1023, < 65536")

	return rootCmd
}

func buildConfigFrom(cmd *cobra.Command, logger *zap.Logger) (*config.BfxConfig, error) {
	port, err := cmd.Flags().GetUint16("serverPort")
	if err != nil {
		return nil, err
	}

	cfg := &config.BfxConfig{
		ServerPort: port,
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	cfg.SetLogger(logger)

	return cfg, nil
}
