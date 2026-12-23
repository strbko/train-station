package main

import (
	"flag"
	"fmt"
	"os"

	"train-station/internal/config"
)

func main() {
	configPath := flag.String("config", os.Getenv("TRADER_CONFIG_FILE"), "optional YAML configuration file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("trader scaffold ready for %s (%s candles), strategy %s\n", cfg.Instrument, cfg.CandleInterval, cfg.Strategy.Name)
}
