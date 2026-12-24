# Train Station Trader

An educational Go project for a long-only BTC-EUR spot trading bot. It has
validated settings that can be read from YAML and overridden with environment
variables. It does not calculate indicators or connect to an exchange yet.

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

The current CLI validates settings and prints a summary; no trading behavior
is wired in yet.

The independent candle validation command can be run manually or in CI:

```sh
go run ./cmd/validate-candles path/to/candles.csv
```

## Verify

```sh
go test ./...
go vet ./...
```

## Project documentation

- [Strategy specification](docs/STRATEGY_SPEC.md)
- [Local candle CSV format and validation command](docs/CANDLE_DATA.md)
- [Engineering and review contract](docs/ENGINEERING.md)
- [Existing HTTP scaffold](docs/deployment.md)
- [OCI account and infrastructure](docs/oci.md)
- [OCI provisioning and first boot](terraform/README.md)

The older HTTP scaffold remains available with `go run ./cmd/server` and is
not part of the trading path.
