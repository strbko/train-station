# Engineering and Review Contract

## Incremental development

Implement one explicitly requested milestone at a time. Each milestone should
add only the concrete behavior and supporting structure needed for that step.
Do not prebuild speculative frameworks or advance to a later milestone without
an explicit request.

Keep the application as one Go program with focused internal packages. Prefer
the standard library. Keep strategy decisions independent of data source and
execution mode so historical backtesting, local paper trading, and exchange
trading can share them. Do not put trading logic in Python.

Put each strategy and its strategy-specific settings in its own package under
`internal/strategy/`. Keep application-wide settings such as capital, market,
fees, and slippage in `internal/config/`. The command entry point composes the
selected strategy with application services; strategy packages should not
depend on CLI or exchange packages. Add a strategy interface only when the
strategy execution contract is defined by an implementation milestone.

## Exchange client layers

Keep shared OKX REST transport and response handling in
`internal/exchange/okx`. Endpoint-specific operations belong in focused
subpackages such as `internal/exchange/okx/marketdata`, which use the shared
client. Add authenticated trading operations only in a trading-focused layer
when that milestone is requested; the shared client currently makes
unauthenticated requests. Generic GET requests have bounded retries, while
generic POST requests are sent once because they may have side effects.

## Review expectations

For each milestone:

1. Explain what changed and why, with links to the relevant files.
2. Run `go test ./...` and `go vet ./...` and report their actual outcomes.
3. State assumptions, limitations, and unresolved questions explicitly.
4. Provide a short code-review checklist.
5. Stop after the requested milestone and wait for an explicit next request.

## Tests

Use the existing `testify` dependency for readable assertions. Prefer
`require` for setup and operations that must succeed before a test can
continue, and `assert` for checks that should report failures while allowing
the remaining checks to run. Use `assert.InDelta` for floating-point
comparisons with an explicit tolerance.

Avoid unrelated refactors. Types and interfaces should be introduced when a
current requirement needs them, with names and comments that make their units
and timestamp semantics clear. Keep candle times in UTC and identify them as
candle-opening times. Validation should reject invalid configuration before
any trading action can be attempted.

Use zap structured fields for application and command status logs. Keep
operational output in logs rather than `fmt.Printf` or the standard `log`
package.
