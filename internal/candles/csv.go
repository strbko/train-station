// Package candles reads and writes the local, exchange-independent OHLCV CSV
// format used for historical candle data.
package candles

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"time"

	"train-station/internal/domain"
)

const (
	// Interval is the required candle spacing.
	Interval = 4 * time.Hour
)

var columns = []string{"timestamp_ms", "open", "high", "low", "close", "volume", "confirmed"}

// ReadOptions controls explicit handling of an unfinished final candle.
type ReadOptions struct {
	// ExcludeTrailingUnconfirmed permits exactly one unconfirmed final row. It
	// validates that row's timestamp and OHLCV fields, then omits it from the
	// returned slice. Unconfirmed rows elsewhere are always errors.
	ExcludeTrailingUnconfirmed bool
}

// ReadCSV parses the fixed CSV format and returns validated confirmed candles
// in their original chronological order. It never sorts or fills gaps.
func ReadCSV(r io.Reader, options ReadOptions) ([]domain.Candle, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = len(columns)
	reader.ReuseRecord = false

	record, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("candle CSV is empty; expected a header")
		}
		return nil, fmt.Errorf("read candle CSV header: %w", err)
	}
	for i, want := range columns {
		if record[i] != want {
			return nil, fmt.Errorf("invalid candle CSV header: column %d is %q, want %q", i+1, record[i], want)
		}
	}

	var rows []domain.Candle
	for rowNumber := 2; ; rowNumber++ {
		record, err = reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read candle CSV row %d: %w", rowNumber, err)
		}
		candle, err := parseRecord(record)
		if err != nil {
			return nil, fmt.Errorf("candle CSV row %d: %w", rowNumber, err)
		}
		rows = append(rows, candle)
	}
	return validateRows(rows, options.ExcludeTrailingUnconfirmed)
}

// WriteCSV validates and writes candles in the canonical CSV format. A single
// unconfirmed final candle may be written so source data can round-trip; the
// reader requires an explicit option to exclude it.
func WriteCSV(w io.Writer, rows []domain.Candle) error {
	if _, err := validateRows(rows, true); err != nil {
		return fmt.Errorf("validate candles for CSV output: %w", err)
	}

	writer := csv.NewWriter(w)
	if err := writer.Write(columns); err != nil {
		return fmt.Errorf("write candle CSV header: %w", err)
	}
	for i, candle := range rows {
		row := []string{
			strconv.FormatInt(candle.OpenTime.UnixMilli(), 10),
			strconv.FormatFloat(candle.Open, 'f', -1, 64),
			strconv.FormatFloat(candle.High, 'f', -1, 64),
			strconv.FormatFloat(candle.Low, 'f', -1, 64),
			strconv.FormatFloat(candle.Close, 'f', -1, 64),
			strconv.FormatFloat(candle.Volume, 'f', -1, 64),
			strconv.FormatBool(candle.Confirmed),
		}
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("write candle CSV row %d: %w", i+2, err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush candle CSV: %w", err)
	}
	return nil
}

// Validate checks a complete in-memory candle history using the same rules as
// ReadCSV. Every candle must be confirmed; no unfinished row is excluded.
func Validate(rows []domain.Candle) error {
	if _, err := validateRows(rows, false); err != nil {
		return err
	}
	return nil
}

func parseRecord(record []string) (domain.Candle, error) {
	openTimeMS, err := strconv.ParseInt(record[0], 10, 64)
	if err != nil {
		return domain.Candle{}, fmt.Errorf("invalid timestamp_ms %q: %w", record[0], err)
	}
	values := make([]float64, 5)
	for i := range values {
		values[i], err = strconv.ParseFloat(record[i+1], 64)
		if err != nil {
			return domain.Candle{}, fmt.Errorf("invalid %s %q: %w", columns[i+1], record[i+1], err)
		}
	}
	var confirmed bool
	switch record[6] {
	case "true":
		confirmed = true
	case "false":
	default:
		return domain.Candle{}, fmt.Errorf("invalid confirmed value %q: want true or false", record[6])
	}
	return domain.Candle{
		OpenTime:  time.UnixMilli(openTimeMS).UTC(),
		Open:      values[0],
		High:      values[1],
		Low:       values[2],
		Close:     values[3],
		Volume:    values[4],
		Confirmed: confirmed,
	}, nil
}

func validateRows(rows []domain.Candle, excludeTrailingUnconfirmed bool) ([]domain.Candle, error) {
	if len(rows) == 0 {
		return nil, errors.New("candle dataset contains no rows")
	}
	confirmedCount := len(rows)
	for i, candle := range rows {
		if !candle.Confirmed {
			if !excludeTrailingUnconfirmed {
				return nil, fmt.Errorf("candle at %s is unconfirmed; explicitly enable trailing-candle exclusion to omit a final unfinished row", candle.OpenTime.UTC().Format(time.RFC3339))
			}
			if i != len(rows)-1 {
				return nil, fmt.Errorf("unconfirmed candle at row %d is not the final row", i+1)
			}
			if i == 0 {
				return nil, errors.New("cannot exclude the only candle: no confirmed candles remain")
			}
			confirmedCount--
		}

		if !candle.OpenTime.Equal(candle.OpenTime.Truncate(Interval)) {
			return nil, fmt.Errorf("candle at row %d is not aligned to a UTC four-hour boundary", i+1)
		}
		if i > 0 {
			delta := candle.OpenTime.Sub(rows[i-1].OpenTime)
			switch {
			case delta == 0:
				return nil, fmt.Errorf("duplicate candle timestamp at row %d", i+1)
			case delta < 0:
				return nil, fmt.Errorf("candle timestamps are not strictly increasing at row %d", i+1)
			case delta != Interval:
				return nil, fmt.Errorf("unexpected interval before row %d: got %s, want %s", i+1, delta, Interval)
			}
		}
		if !finitePositive(candle.Open) || !finitePositive(candle.High) || !finitePositive(candle.Low) || !finitePositive(candle.Close) {
			return nil, fmt.Errorf("candle at row %d has a nonpositive or nonfinite OHLC price", i+1)
		}
		if !finiteNonnegative(candle.Volume) {
			return nil, fmt.Errorf("candle at row %d has a negative or nonfinite volume", i+1)
		}
		if candle.High < math.Max(candle.Open, candle.Close) || candle.Low > math.Min(candle.Open, candle.Close) || candle.High < candle.Low {
			return nil, fmt.Errorf("candle at row %d has invalid OHLC bounds", i+1)
		}
	}
	return rows[:confirmedCount], nil
}

func finitePositive(v float64) bool {
	return v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func finiteNonnegative(v float64) bool {
	return v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}
