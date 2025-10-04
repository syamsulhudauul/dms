package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/sirupsen/logrus"
	"github.com/syamsulhudauul/dms/internal/config"
	"github.com/syamsulhudauul/dms/internal/server"
)

func main() {
	var (
		configPath = flag.String("config", "./config.json", "Path to configuration file")
		port       = flag.String("port", "8080", "Server port")
		logLevel   = flag.String("log-level", "info", "Log level (debug, info, warn, error)")
	)
	flag.Parse()

	// Setup logging
	level, err := logrus.ParseLevel(*logLevel)
	if err != nil {
		logrus.WithError(err).Fatal("Invalid log level")
	}
	logrus.SetLevel(level)
	logrus.SetFormatter(&logrus.JSONFormatter{})

	// Load configuration
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to load configuration")
	}

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Create and start MCP server
	mcpServer, err := server.NewMCPServer(cfg)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to create MCP server")
	}

	// Start server in goroutine
	go func() {
		if err := mcpServer.Start(ctx, *port); err != nil {
			logrus.WithError(err).Error("Server error")
			cancel()
		}
	}()

	logrus.WithField("port", *port).Info("MCP server started")

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigChan:
		logrus.WithField("signal", sig).Info("Received shutdown signal")
	case <-ctx.Done():
		logrus.Info("Context cancelled")
	}

	// Graceful shutdown
	logrus.Info("Shutting down server...")
	if err := mcpServer.Shutdown(ctx); err != nil {
		logrus.WithError(err).Error("Error during shutdown")
	}
	logrus.Info("Server stopped")
}