# Milestone Notes

This is the short project handoff log. Update it at the end of each explicitly
requested milestone with the delivered scope, verification results, and any
open limitations. Keep detailed behavior in the strategy and engineering
specifications.

## Completed

### Milestone 1: Initial project

- Set up the Go module, `cmd/trader`, domain types, and separated strategy
  settings under `internal/strategy/`.
- Added validated YAML and environment configuration using cleanenv, safe
  defaults, configuration tests, and the initial README/specification docs.
- Trading behavior was not implemented.

### Milestone 2: Historical candle data handling

- Added the strict OHLCV CSV reader/writer, candle validation, deterministic
  synthetic fixtures, and round-trip/data-quality tests.
- Kept manual and CI data operations in the separate `cmd/candle-data`
  executable with `validate` and `download` subcommands; they do not run through
  `cmd/trader`.

### Milestone 3: OKX Europe public candle download

- Added BTC-EUR SPOT verification and paginated confirmed 4H history download
  from the EEA REST API, CSV output, and coverage metadata.
- Added testable HTTP behavior, bounded GET retries, and request pacing. The
  generic core is `internal/exchange/okx`; endpoint-specific candle work is in
  `internal/exchange/okx/marketdata`.
- The core exposes generic GET and POST methods. It is unauthenticated; POST is
  sent once. No order placement or exchange trading behavior exists.
- Verification passed after the core/market-data separation: `go test ./...`,
  `go vet ./...`, and `go build ./...`.

### Milestone 4: Mathematical indicators

- Added incremental float64 EMA20/50/200 and Wilder ATR14 calculations in
  `internal/strategy/emacross`, with readiness flags, previous EMA values,
  confirmed-candle validation, and strictly increasing timestamps.
- EMA-N is seeded and ready at zero-based index N-1. ATR14 uses only true
  ranges with a previous close and is seeded at index 14. A planned minimum
  signal warmup of 1,000 four-hour candles is documented, but no signal logic
  or warmup gate is implemented.
- Added formula, readiness/index, invalid-input, constant-price, gap true-range,
  and independent reference-calculation tests.

## Latest follow-up

- Refactored `historyCandles` into page fetching/parsing, overlap merging,
  range/confirmation filtering, and domain conversion helpers.
- Ran `gofmt` and `git diff --check`. Tests and vet have not been rerun after
  this readability refactor.

## Current boundary

Indicators, strategy signal generation, backtesting, local paper trading,
authenticated OKX requests, and order execution remain unimplemented. Work
should continue only from the next milestone explicitly requested by the user.
