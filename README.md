# Train Station Trader

An educational Go project for a long-only BTC-EUR spot trading bot. It has
validated settings that can be read from YAML and overridden with environment
variables. Its download command reads public OKX Europe market data. Trading
indicators and execution are not implemented yet.

## Build and run

```sh
go build ./cmd/trader
go run ./cmd/trader -config config.example.yaml
```

Without `-config`, the CLI reads `TRADER_*` environment variables over safe
built-in defaults. Set `TRADER_CONFIG_FILE` to provide the YAML path through the
environment. When using both sources, environment values override YAML values.

See [config.example.yaml](config.example.yaml) for the available settings and
environment variable names in [internal/config/config.go](internal/config/config.go)
and [internal/strategy/emacross/config.go](internal/strategy/emacross/config.go).

The trading entry point validates settings and prints a summary; no trading
behavior is wired in yet.

The independent candle-data utility supports both downloading and validating
historical data for backtesting and offline strategy analysis:

```sh
go run ./cmd/candle-data validate path/to/candles.csv
```

Download public BTC-EUR history:

```sh
go run ./cmd/candle-data download --symbol BTC-EUR --timeframe 4h --start 2022-01-01 --output data/btc-eur.csv
```

The end date defaults to the current UTC date and can be set with `--end
YYYY-MM-DD`. A `.metadata.json` sidecar records the requested and actual
coverage. See [local candle data documentation](docs/CANDLE_DATA.md).

## Verify

```sh
go test ./...
go vet ./...
```

## Project documentation

- [Milestone handoff notes](docs/MILESTONES.md)
- [Strategy specification](docs/STRATEGY_SPEC.md)
- [Local candle CSV format and validation command](docs/CANDLE_DATA.md)
- [Engineering and review contract](docs/ENGINEERING.md)
- [Existing HTTP scaffold](docs/deployment.md)
- [OCI account and infrastructure](docs/oci.md)
- [OCI provisioning and first boot](terraform/README.md)

The older HTTP scaffold remains available with `go run ./cmd/server` and is
not part of the trading path.
