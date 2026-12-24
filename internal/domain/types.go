// Package domain contains the trading concepts shared by the application.
package domain

import "time"

// Candle is one OHLCV bar. OpenTime is the UTC instant at which the candle
// interval begins; it is not the candle close or the time it was received.
// Candles in historical data should be ordered by OpenTime and represent
// completed intervals when supplied to strategy logic.
type Candle struct {
	OpenTime time.Time
	Open     float64
	High     float64
	Low      float64
	Close    float64
	Volume   float64
	// Confirmed is true only when the full candle interval has closed.
	Confirmed bool
}

// Instrument identifies a spot market. Symbol uses the exchange's market
// identifier (for example, BTC-EUR on OKX Europe).
type Instrument struct {
	Venue  string
	Symbol string
	Base   string
	Quote  string
}

// Position describes a long spot position and its fixed initial protective
// stop. EntryTime is the UTC fill time; SignalCandleOpenTime records the
// completed candle that produced its entry signal.
type Position struct {
	Instrument           Instrument
	EntryTime            time.Time
	SignalCandleOpenTime time.Time
	EntryPrice           float64
	Quantity             float64
	InitialStopPrice     float64
}

// SignalAction is the requested long-only strategy action.
type SignalAction string

const (
	// EnterLong requests opening a spot position.
	EnterLong SignalAction = "enter_long"
	// ExitLong requests closing the open spot position.
	ExitLong SignalAction = "exit_long"
)

// TradingSignal is a strategy decision made from a completed candle. Candle
// timestamps refer to the candle's UTC opening time. ReferencePrice is the
// completed candle close used to evaluate the signal, not an execution price.
type TradingSignal struct {
	Instrument           Instrument
	Action               SignalAction
	SignalCandleOpenTime time.Time
	ReferencePrice       float64
}
