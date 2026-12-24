// Command validate-candles validates a local four-hour candle CSV file.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"train-station/internal/candles"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("validate-candles", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	excludeTrailing := flags.Bool("exclude-trailing-unconfirmed", false, "exclude one unconfirmed final candle")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: validate-candles [-exclude-trailing-unconfirmed] <file.csv>")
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
	fmt.Printf("Candles: %d\n", len(data))
	fmt.Printf("First timestamp: %s\n", first.Format(time.RFC3339))
	fmt.Printf("Last timestamp: %s\n", last.Format(time.RFC3339))
	fmt.Printf("Total historical coverage: %s\n", coverage)
	fmt.Println("Contiguous and valid: yes")
	return nil
}
