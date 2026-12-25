package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"train-station/internal/candles"
	"train-station/internal/domain"
	"train-station/internal/exchange/okx"
	"train-station/internal/exchange/okx/marketdata"
)

type downloadMetadata struct {
	Exchange                 string    `json:"exchange"`
	RESTBaseURL              string    `json:"rest_base_url"`
	InstrumentID             string    `json:"instrument_id"`
	InstrumentType           string    `json:"instrument_type"`
	Timeframe                string    `json:"timeframe"`
	RequestedStartUTC        string    `json:"requested_start_utc"`
	RequestedEndExclusiveUTC string    `json:"requested_end_exclusive_utc"`
	ActualCoverageStartUTC   string    `json:"actual_coverage_start_utc"`
	ActualCoverageEndUTC     string    `json:"actual_coverage_end_utc"`
	CandleCount              int       `json:"candle_count"`
	DownloadedAtUTC          time.Time `json:"downloaded_at_utc"`
}

func runDownload(args []string, logger *zap.Logger) error {
	flags := flag.NewFlagSet("download", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	symbol := flags.String("symbol", "BTC-EUR", "OKX spot instrument ID")
	timeframe := flags.String("timeframe", "4h", "candle timeframe (4h only)")
	startDate := flags.String("start", "", "inclusive start date in UTC (YYYY-MM-DD)")
	endDate := flags.String("end", time.Now().UTC().Format("2006-01-02"), "inclusive end date in UTC (YYYY-MM-DD)")
	output := flags.String("output", "", "output CSV path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage: candle-data download --symbol BTC-EUR --timeframe 4h --start YYYY-MM-DD [--end YYYY-MM-DD] --output path.csv")
	}
	if *timeframe != "4h" {
		return fmt.Errorf("unsupported timeframe %q: only 4h is supported", *timeframe)
	}
	if *startDate == "" || *output == "" {
		return errors.New("--start and --output are required")
	}
	start, err := time.Parse("2006-01-02", *startDate)
	if err != nil {
		return fmt.Errorf("parse --start date: %w", err)
	}
	endDay, err := time.Parse("2006-01-02", *endDate)
	if err != nil {
		return fmt.Errorf("parse --end date: %w", err)
	}
	if endDay.Before(start) {
		return errors.New("--end must not be before --start")
	}
	endExclusive := endDay.AddDate(0, 0, 1)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	apiClient := okx.NewClient(okx.ClientOptions{})
	client := marketdata.NewClient(apiClient)
	instrument, data, err := client.Download(ctx, *symbol, start, endExclusive)
	if err != nil {
		return err
	}
	if err := candles.Validate(data); err != nil {
		return fmt.Errorf("validate downloaded data: %w", err)
	}
	if err := writeCSVFile(*output, data); err != nil {
		return err
	}
	first := data[0].OpenTime.UTC()
	lastExclusive := data[len(data)-1].OpenTime.UTC().Add(candles.Interval)
	metadata := downloadMetadata{
		Exchange:                 "OKX Europe",
		RESTBaseURL:              okx.EuropeRESTBaseURL,
		InstrumentID:             instrument.ID,
		InstrumentType:           instrument.Type,
		Timeframe:                *timeframe,
		RequestedStartUTC:        start.Format(time.RFC3339),
		RequestedEndExclusiveUTC: endExclusive.Format(time.RFC3339),
		ActualCoverageStartUTC:   first.Format(time.RFC3339),
		ActualCoverageEndUTC:     lastExclusive.Format(time.RFC3339),
		CandleCount:              len(data),
		DownloadedAtUTC:          time.Now().UTC(),
	}
	if err := writeMetadata(*output+".metadata.json", metadata); err != nil {
		return err
	}
	logger.Info("historical candles downloaded",
		zap.String("exchange", metadata.Exchange),
		zap.String("instrument_id", instrument.ID),
		zap.String("timeframe", *timeframe),
		zap.Int("candles", len(data)),
		zap.String("requested_start_utc", start.Format(time.RFC3339)),
		zap.String("requested_end_utc_exclusive", endExclusive.Format(time.RFC3339)),
		zap.String("actual_coverage_start_utc", first.Format(time.RFC3339)),
		zap.String("actual_coverage_end_utc_exclusive", lastExclusive.Format(time.RFC3339)),
		zap.String("csv_path", *output),
		zap.String("metadata_path", *output+".metadata.json"),
	)
	return nil
}

func writeCSVFile(path string, data []domain.Candle) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".candles-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary CSV: %w", err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := candles.WriteCSV(temp, data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write candle CSV: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("sync candle CSV: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close candle CSV: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace candle CSV: %w", err)
	}
	return nil
}

func writeMetadata(path string, metadata downloadMetadata) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create metadata directory: %w", err)
	}
	contents, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return fmt.Errorf("encode download metadata: %w", err)
	}
	contents = append(contents, '\n')
	if err := os.WriteFile(path, contents, 0o644); err != nil {
		return fmt.Errorf("write download metadata: %w", err)
	}
	return nil
}
