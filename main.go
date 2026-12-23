package main

import (
	"bfx/cmd"
	"context"
	"os/signal"
	"syscall"

	"go.uber.org/zap"
)

func main() {
	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	defer logger.Sync() //nolint:errcheck // best way to close logger

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	rootCmd := cmd.NewRootCmd(logger)

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		logger.Error("root command error: ", zap.Error(err))
	}
}
