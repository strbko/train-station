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
go run ./cmd/candle-data validate path/to/candles.csv
```

To exclude one trailing unfinished candle:

```sh
go run ./cmd/candle-data validate -exclude-trailing-unconfirmed path/to/candles.csv
```

The reported coverage runs from the first candle's opening time through the
end of the last confirmed four-hour candle. The fixture in
`internal/candles/testdata/` is synthetic and is not real market data.

## OKX Europe download

Download public BTC-EUR spot candles without credentials:

```sh
go run ./cmd/candle-data download --symbol BTC-EUR --timeframe 4h --start 2022-01-01 --output data/btc-eur.csv
```

`--start` and `--end` are inclusive UTC calendar dates. `--end` defaults to
the current UTC date. The command verifies the live SPOT instrument first,
requests history pages of at most 100 records, and writes confirmed candles
through the same CSV validation layer. It also writes
`<output>.metadata.json` with the exchange, instrument, timeframe, requested
range, and actual returned coverage. Actual coverage can be narrower than the
requested range when older data is unavailable.

The client follows the [official OKX V5 API documentation](https://my.okx.com/docs-v5/en/)
for the public SPOT instruments endpoint, history-candles query parameters,
response fields, and confirmation flag. The API documentation currently lists
a 300-record maximum for this endpoint; this client deliberately requests 100
records per page and follows the `after` cursor for older data.
