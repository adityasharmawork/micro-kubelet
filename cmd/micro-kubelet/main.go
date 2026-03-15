package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/adityasharmawork/micro-kubelet/internal/config"
	"github.com/adityasharmawork/micro-kubelet/internal/controller"
	"github.com/adityasharmawork/micro-kubelet/internal/reconciler"
	"github.com/adityasharmawork/micro-kubelet/internal/runtime"
	"github.com/adityasharmawork/micro-kubelet/internal/status"
)

func main() {
	// Parse CLI flags.
	cfg := config.Parse()

	// Set up structured logging.
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	logger.Info("micro-kubelet starting",
		"stateFile", cfg.StateFile,
		"statusFile", cfg.StatusFile,
		"interval", cfg.Interval,
	)

	// Create Docker runtime and verify connectivity.
	rt, err := runtime.NewDockerRuntime(logger)
	if err != nil {
		logger.Error("failed to create docker runtime", "error", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := rt.Ping(ctx); err != nil {
		logger.Error("docker daemon is not reachable", "error", err)
		logger.Error("ensure Docker is running and your user is in the 'docker' group")
		os.Exit(1)
	}
	logger.Info("docker daemon connected")

	// Wire up components.
	rec := reconciler.NewReconciler(rt, logger)
	reporter := status.NewReporter(cfg.StatusFile, logger)
	loop := controller.NewSyncLoop(rec, rt, reporter, cfg.StateFile, cfg.Interval, logger)

	// Run the reconciliation loop until interrupted.
	if err := loop.Run(ctx); err != nil && ctx.Err() != nil {
		logger.Info("shutting down gracefully")
	}
}
