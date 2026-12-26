package emacross

import (
	"errors"
	"fmt"
	"math"
	"time"

	"train-station/internal/domain"
)

// DefaultIndicatorWarmupCandles is the planned minimum history before a
// future signal evaluator may consider indicators. Indicator readiness itself
// is based on each indicator's seed period, not this application warmup.
const DefaultIndicatorWarmupCandles = 1000

// Value is a float64 indicator observation. Ready is false until its seed is
// complete; Value is meaningful only when Ready is true.
type Value struct {
	Value float64
	Ready bool
}

// EMAValue includes the preceding completed EMA observation for crossover
// consumers. PreviousReady is false until two consecutive ready observations
// have been processed.
type EMAValue struct {
	Value         float64
	Ready         bool
	Previous      float64
	PreviousReady bool
}

// Snapshot is the indicator state after processing one completed candle.
// CandleIndex is zero-based from the first candle passed to the calculator.
type Snapshot struct {
	CandleIndex int
	EMA20       EMAValue
	EMA50       EMAValue
	EMA200      EMAValue
	ATR14       Value
	TrueRange   Value
}

type emaState struct {
	period    int
	count     int
	sum       float64
	value     float64
	ready     bool
	prev      float64
	prevReady bool
}

func (e *emaState) update(close float64) error {
	if !e.ready {
		e.sum += close
		e.count++
		if e.count == e.period {
			e.value = e.sum / float64(e.period)
			if !finite(e.value) {
				return errors.New("EMA seed is nonfinite")
			}
			e.ready = true
		}
		return nil
	}

	alpha := 2 / float64(e.period+1)
	next := e.value + alpha*(close-e.value)
	if !finite(next) {
		return errors.New("EMA value is nonfinite")
	}
	e.prev = e.value
	e.prevReady = true
	e.value = next
	return nil
}

// IndicatorCalculator incrementally computes EMA20, EMA50, EMA200, and
// Wilder ATR14 from chronologically supplied, confirmed candles.
type IndicatorCalculator struct {
	emas           [3]emaState
	atrPeriod      int
	atrCount       int
	atrSeedSum     float64
	atr            float64
	atrReady       bool
	prevClose      float64
	prevCloseReady bool
	lastTime       time.Time
	count          int
	lastTR         float64
	lastTRReady    bool
}

// NewIndicatorCalculator creates the standard EMA20/50/200 and Wilder ATR14
// calculator.
func NewIndicatorCalculator() *IndicatorCalculator {
	return &IndicatorCalculator{
		emas:      [3]emaState{{period: 20}, {period: 50}, {period: 200}},
		atrPeriod: 14,
	}
}

// Update consumes one completed candle. Inputs must be valid and timestamps
// strictly increasing. An error leaves calculator state unchanged.
func (c *IndicatorCalculator) Update(candle domain.Candle) (Snapshot, error) {
	if err := validateIndicatorCandle(candle); err != nil {
		return Snapshot{}, err
	}
	if !c.lastTime.IsZero() && !candle.OpenTime.After(c.lastTime) {
		return Snapshot{}, fmt.Errorf("candle timestamp %s is not after previous timestamp %s", candle.OpenTime, c.lastTime)
	}

	tr, trReady := candle.High-candle.Low, c.prevCloseReady
	if trReady {
		tr = math.Max(tr, math.Abs(candle.High-c.prevClose))
		tr = math.Max(tr, math.Abs(candle.Low-c.prevClose))
	}
	if !finite(tr) || tr < 0 {
		return Snapshot{}, errors.New("true range is invalid or nonfinite")
	}

	// Compute on a copy so overflow or any failed update cannot partially
	// advance the calculator.
	next := *c
	for i := range next.emas {
		if err := next.emas[i].update(candle.Close); err != nil {
			return Snapshot{}, fmt.Errorf("update EMA%d: %w", next.emas[i].period, err)
		}
	}
	if trReady {
		if !next.atrReady {
			next.atrSeedSum += tr
			next.atrCount++
			if next.atrCount == next.atrPeriod {
				next.atr = next.atrSeedSum / float64(next.atrPeriod)
				if !finite(next.atr) {
					return Snapshot{}, errors.New("ATR seed is nonfinite")
				}
				next.atrReady = true
			}
		} else {
			next.atr += (tr - next.atr) / float64(next.atrPeriod)
			if !finite(next.atr) {
				return Snapshot{}, errors.New("ATR value is nonfinite")
			}
		}
	}
	next.prevClose, next.prevCloseReady = candle.Close, true
	next.lastTime = candle.OpenTime
	next.count++
	next.lastTR, next.lastTRReady = tr, trReady
	*c = next
	return c.snapshot(), nil
}

// Current returns the latest snapshot. Before the first update, all values
// are explicitly not ready and CandleIndex is -1.
func (c *IndicatorCalculator) Current() Snapshot { return c.snapshot() }

func (c *IndicatorCalculator) snapshot() Snapshot {
	return Snapshot{
		CandleIndex: c.count - 1,
		EMA20:       emaSnapshot(c.emas[0]),
		EMA50:       emaSnapshot(c.emas[1]),
		EMA200:      emaSnapshot(c.emas[2]),
		ATR14:       Value{Value: c.atr, Ready: c.atrReady},
		TrueRange:   Value{Value: c.lastTR, Ready: c.lastTRReady},
	}
}

func emaSnapshot(e emaState) EMAValue {
	return EMAValue{Value: e.value, Ready: e.ready, Previous: e.prev, PreviousReady: e.prevReady}
}

func validateIndicatorCandle(c domain.Candle) error {
	if c.OpenTime.IsZero() {
		return errors.New("candle open time is required")
	}
	if !c.Confirmed {
		return errors.New("indicator input candle must be confirmed")
	}
	for _, price := range []struct {
		name  string
		value float64
	}{{"open", c.Open}, {"high", c.High}, {"low", c.Low}, {"close", c.Close}} {
		if !finite(price.value) || price.value <= 0 {
			return fmt.Errorf("candle %s must be finite and positive", price.name)
		}
	}
	if c.High < c.Low || c.High < c.Open || c.High < c.Close || c.Low > c.Open || c.Low > c.Close {
		return errors.New("candle has invalid OHLC bounds")
	}
	return nil
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }
