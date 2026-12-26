# Strategy Specification

This document defines the initial strategy and the assumptions future
implementations must share. Historical backtesting, local paper trading, and
exchange trading must use the same strategy decisions.

## Scope and terminology

- **Instrument:** OKX Europe BTC-EUR spot.
- **Candle:** OHLCV observations for one interval. Its timestamp is the UTC
  opening instant of the interval. A candle is **completed** only after its
  full interval has elapsed and the data source confirms its close.
- **Signal candle:** The completed candle whose values produce a strategy
  decision. Its timestamp always identifies its UTC opening time.
- **Position:** One long BTC spot holding. The initial version permits at most
  one open position, with no leverage, margin, short selling, pyramiding, or
  automatic re-entry after a stop.
- **Entry price:** The actual modeled or reported fill price, including
  slippage. It is not necessarily the signal candle close or next candle open.
- **Initial stop:** A fixed price threshold calculated once at entry. It does
  not trail or change during the position's lifetime.

The target candle interval is four hours, aligned to UTC boundaries. Indicator
inputs use completed candle closing prices only.

## Indicators

### EMA

For closing price `C[t]` and period `N`, use `alpha = 2 / (N + 1)` and
`EMA[t] = alpha * C[t] + (1 - alpha) * EMA[t-1]`. Seed the first EMA value with
the simple average of the first `N` completed closes. No EMA value exists before
that seed is available. The strategy uses periods 20, 50, and 200.

### ATR

For each completed candle after the first, true range is the maximum of:

1. `high - low`
2. `abs(high - previous close)`
3. `abs(low - previous close)`

True range is not ready for the first candle because it has no previous close.
Seed ATR14 with the arithmetic mean of the first 14 valid true ranges, then use
Wilder smoothing: `ATR[t] = ATR[t-1] + (TR[t] - ATR[t-1]) / 14`. The ATR seed
therefore becomes ready at zero-based candle index 14.

EMA-N becomes ready at zero-based candle index `N - 1`, seeded from closes at
indices `0` through `N - 1`. The first Wilder-smoothed EMA update occurs at
index `N`. A signal evaluator's planned default historical warmup is at least
1,000 four-hour candles; this is separate from individual indicator readiness
and is not enforced by the indicator calculator.

## Entry and exit rules

Evaluate signals only after a candle is confirmed closed and only when required
indicator values are available.

- **Enter long:** EMA20 crosses above EMA50, meaning the previous completed
  candle had `EMA20 <= EMA50` and the signal candle has `EMA20 > EMA50`; and the
  signal candle close is above EMA200.
- **Exit long:** EMA20 crosses below EMA50, meaning the previous completed
  candle had `EMA20 >= EMA50` and the signal candle has `EMA20 < EMA50`.
- **Protective stop:** A long position exits when the market reaches or passes
  its fixed initial stop.

No take-profit target or trailing stop is used. Do not enter while a position
is open. After a stop closes a position, do not automatically re-enter; a later
fresh qualifying crossover may produce a new signal.

## Initial stop and position sizing

At entry, set `initial stop = actual entry price - 2 * ATR14(signal candle)`.
The ATR is from the candle that generated the entry signal, and the stop remains
fixed thereafter. If costs or an execution gap make the resulting stop invalid
(not below entry), the trade is not eligible to open.

Initial account equity is EUR 10,000 by default. Risk per trade is at most 1%
of current account equity, including expected entry and exit trading fees.
Position notional at entry is capped at 40% of current account equity. Fees
default to 0.20% per side and are configurable. Slippage is modeled separately
from fees and defaults to zero until configured.

For sizing, use expected loss per BTC from the actual entry fill to the stop
exit, adding the expected fee on each side. Size is the smaller of the risk
budget divided by that per-unit loss and the notional cap divided by entry
price. Future execution implementations must account for modeled slippage in
the prices used for both risk and notional calculations. Reject a trade if
these calculations produce a nonpositive or nonfinite size.

## Backtesting assumptions

- Signals use only completed candles. A signal from candle `t` cannot execute
  before candle `t+1` opens.
- Historical entries are filled at the next candle open adjusted upward for
  configured buy slippage. A long exit is adjusted downward for sell slippage.
- Charge the configured fee on each filled side, calculated from that side's
  fill notional.
- For a protective stop within a candle, use the stop price as the reference
  fill if the candle trades through the stop. If the candle opens below the
  stop, use that candle's open as the reference fill to model a gap through
  the stop. Apply sell slippage and the exit fee to that reference fill.
- If a candle's low reaches the stop and its high also reaches an exit signal's
  notional reference price, the stop takes precedence. Candle OHLC data cannot
  establish intrabar event order.
- The first candle after a signal is eligible for execution. If its data is
  missing, no fill is inferred; the backtest must wait for the next available
  candle open and report the gap in data.
- Use UTC candle opening timestamps and stable ordering for repeatable results.

These are modeling assumptions, not exchange execution guarantees. Live order
handling and exchange-specific precision remain future work.
