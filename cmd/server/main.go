package main

import (
	"net/http"
	"os"

	"go.uber.org/zap"

	"train-station/internal/httpserver"
)

func main() {
	const addr = ":8080"
	logger := zap.Must(zap.NewProduction())
	defer func() { _ = logger.Sync() }()

	logger.Info("server listening", zap.String("address", addr))
	if err := http.ListenAndServe(addr, httpserver.New()); err != nil {
		logger.Error("server stopped", zap.Error(err))
		_ = logger.Sync()
		os.Exit(1)
	}
}
