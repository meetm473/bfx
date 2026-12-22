package main

import (
	"os"

	"bfx/cmd"
	"bfx/internal/config"

	"go.uber.org/zap"
)

func main() {
	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	defer logger.Sync()

	rootCmd := cmd.NewRootCmd(logger, func(cfg *config.BfxConfig) error {
		return nil
	})

	if err := rootCmd.Execute(); err != nil {
		logger.Error("root command execute error: ", zap.Error(err))
		os.Exit(1)
	}
}
