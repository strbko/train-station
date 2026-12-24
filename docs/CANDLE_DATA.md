# Local Candle CSV

The exchange-independent OHLCV file format has this exact header and column
order:

```csv
timestamp_ms,open,high,low,close,volume,confirmed
```

- `timestamp_ms` is the candle opening time as Unix milliseconds. Values must
  align to UTC four-hour boundaries.
- `open`, `high`, `low`, and `close` are positive finite prices.
- `volume` is nonnegative finite base-currency volume.
- `confirmed` is exactly `true` or `false`. A `true` row represents a fully
  closed candle.

Rows must already be chronological and exactly four hours apart. The loader
rejects duplicates, out-of-order rows, gaps, invalid OHLC bounds, malformed
values, and unconfirmed rows. It never sorts or fills missing data. One
unconfirmed final row can be explicitly excluded with
`-exclude-trailing-unconfirmed`; an unconfirmed row in the middle is always an
error. The returned history contains confirmed candles only.

Validate a file with:

```sh
go run ./cmd/validate-candles path/to/candles.csv
```

To exclude one trailing unfinished candle:

```sh
go run ./cmd/validate-candles -exclude-trailing-unconfirmed path/to/candles.csv
```

The reported coverage runs from the first candle's opening time through the
end of the last confirmed four-hour candle. The fixture in
`internal/candles/testdata/` is synthetic and is not real market data.
