package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"go.uber.org/zap"

	"train-station/internal/candles"
)

func runValidate(args []string, logger *zap.Logger) error {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	excludeTrailing := flags.Bool("exclude-trailing-unconfirmed", false, "exclude one unconfirmed final candle")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: candle-data validate [-exclude-trailing-unconfirmed] <file.csv>")
	}

	file, err := os.Open(flags.Arg(0))
	if err != nil {
		return fmt.Errorf("open candle CSV: %w", err)
	}
	defer file.Close()

	data, err := candles.ReadCSV(file, candles.ReadOptions{ExcludeTrailingUnconfirmed: *excludeTrailing})
	if err != nil {
		return err
	}
	first := data[0].OpenTime.UTC()
	last := data[len(data)-1].OpenTime.UTC()
	coverage := last.Sub(first) + candles.Interval
	logger.Info("candle dataset is valid and contiguous",
		zap.Int("candles", len(data)),
		zap.String("first_open_time_utc", first.Format(time.RFC3339)),
		zap.String("last_open_time_utc", last.Format(time.RFC3339)),
		zap.String("historical_coverage", coverage.String()),
		zap.Bool("valid", true),
		zap.Bool("contiguous", true),
	)
	return nil
}
