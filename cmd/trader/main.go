package main

import (
	"flag"
	"os"

	"go.uber.org/zap"

	"train-station/internal/config"
)

func main() {
	logger := zap.Must(zap.NewProduction())
	defer func() { _ = logger.Sync() }()

	configPath := flag.String("config", os.Getenv("TRADER_CONFIG_FILE"), "optional YAML configuration file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Fatal("configuration is invalid", zap.Error(err))
	}
	logger.Info("trader scaffold ready",
		zap.String("instrument", cfg.Instrument),
		zap.String("candle_interval", cfg.CandleInterval),
		zap.String("strategy", cfg.Strategy.Name),
	)
}
