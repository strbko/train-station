// Command candle-data downloads and validates historical candle datasets for
// backtesting and other offline strategy analysis.
package main

import (
	"errors"
	"fmt"
	"os"

	"go.uber.org/zap"
)

func main() {
	logger := zap.Must(zap.NewProduction())
	defer func() { _ = logger.Sync() }()
	if err := run(os.Args[1:], logger); err != nil {
		logger.Error("candle-data command failed", zap.Error(err))
		_ = logger.Sync()
		os.Exit(1)
	}
}

func run(args []string, logger *zap.Logger) error {
	if len(args) == 0 {
		return errors.New("usage: candle-data <download|validate> [options]")
	}
	switch args[0] {
	case "download":
		return runDownload(args[1:], logger)
	case "validate":
		return runValidate(args[1:], logger)
	default:
		return fmt.Errorf("unknown candle-data command %q; choose download or validate", args[0])
	}
}
