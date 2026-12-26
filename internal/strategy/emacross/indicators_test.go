package emacross

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"train-station/internal/domain"
)

func TestEMASeedIndexAndOneStep(t *testing.T) {
	c := NewIndicatorCalculator()
	for i := 0; i < 20; i++ {
		snapshot, err := c.Update(testCandle(i, 100, 100, 100, 100))
		require.NoError(t, err)
		assert.Equal(t, i == 19, snapshot.EMA20.Ready, "EMA20 readiness at candle %d", i)
		assert.False(t, snapshot.EMA50.Ready)
		assert.False(t, snapshot.EMA200.Ready)
	}

	snapshot, err := c.Update(testCandle(20, 110, 110, 110, 110))
	require.NoError(t, err)
	assert.InDelta(t, 100.95238095, snapshot.EMA20.Value, 1e-8)
	assert.True(t, snapshot.EMA20.PreviousReady)
	assert.InDelta(t, 100, snapshot.EMA20.Previous, 1e-12)
}

func TestATRSeedIndexWilderStepAndGapTrueRange(t *testing.T) {
	c := NewIndicatorCalculator()
	// Candle 0 has no previous close and is excluded from the ATR seed.
	for i := 0; i < 14; i++ {
		low := 100.0
		if i > 0 {
			low = 99 // Each of the first 13 valid true ranges is 1.
		}
		snapshot, err := c.Update(testCandle(i, 100, 100, low, 100))
		require.NoError(t, err)
		assert.False(t, snapshot.ATR14.Ready, "ATR became ready at candle %d", i)
	}

	snapshot, err := c.Update(testCandle(14, 100, 100, 99, 100))
	require.NoError(t, err)
	assert.True(t, snapshot.ATR14.Ready)
	assert.InDelta(t, 1, snapshot.ATR14.Value, 1e-12)

	// A gap from previous close 100 to low 1400 produces TR 1300.
	snapshot, err = c.Update(testCandle(15, 1400, 1400, 1400, 1400))
	require.NoError(t, err)
	assert.InDelta(t, 1300, snapshot.TrueRange.Value, 0)
	assert.InDelta(t, 1+(1300.0-1)/14, snapshot.ATR14.Value, 1e-12)
}

func TestATRWilderReferenceStep(t *testing.T) {
	c := NewIndicatorCalculator()
	for i := 0; i < 14; i++ {
		// Indices 1 through 14 each have TR 500, so the seed is 500.
		high, low := 500.0, 500.0
		if i > 0 {
			high, low = 1000, 500
		}
		_, err := c.Update(testCandle(i, 500, high, low, 500))
		require.NoError(t, err)
	}

	snapshot, err := c.Update(testCandle(14, 500, 1000, 500, 500))
	require.NoError(t, err)
	assert.InDelta(t, 500, snapshot.ATR14.Value, 1e-12)

	snapshot, err = c.Update(testCandle(15, 1800, 1800, 1800, 1800))
	require.NoError(t, err)
	assert.InDelta(t, 1300, snapshot.TrueRange.Value, 0)
	assert.InDelta(t, 557.1428571428571, snapshot.ATR14.Value, 1e-10)
}

func TestConstantPricesAndReadinessIndices(t *testing.T) {
	c := NewIndicatorCalculator()
	for i := 0; i <= 200; i++ {
		snapshot, err := c.Update(testCandle(i, 42, 42, 42, 42))
		require.NoError(t, err)

		assert.Equal(t, i >= 19, snapshot.EMA20.Ready, "EMA20 readiness at candle %d", i)
		assert.Equal(t, i >= 49, snapshot.EMA50.Ready, "EMA50 readiness at candle %d", i)
		assert.Equal(t, i >= 199, snapshot.EMA200.Ready, "EMA200 readiness at candle %d", i)
		assert.Equal(t, i >= 14, snapshot.ATR14.Ready, "ATR14 readiness at candle %d", i)

		for _, ema := range []EMAValue{snapshot.EMA20, snapshot.EMA50, snapshot.EMA200} {
			if ema.Ready {
				assert.InDelta(t, 42, ema.Value, 1e-12)
			}
		}
		if snapshot.ATR14.Ready {
			assert.InDelta(t, 0, snapshot.ATR14.Value, 1e-12)
		}
	}
}

func TestIncrementalMatchesIndependentReference(t *testing.T) {
	c := NewIndicatorCalculator()
	rows := make([]domain.Candle, 1000)
	for i := range rows {
		close := 100 + math.Sin(float64(i)/8)*7 + float64(i)*0.013
		rows[i] = testCandle(i, close, close+1.3, close-0.8, close)
	}
	reference := calculateReference(rows)

	for i, candle := range rows {
		got, err := c.Update(candle)
		require.NoError(t, err)
		want := reference[i]

		assert.Equal(t, want.ema20Ready, got.EMA20.Ready, "EMA20 readiness at candle %d", i)
		assert.Equal(t, want.ema50Ready, got.EMA50.Ready, "EMA50 readiness at candle %d", i)
		assert.Equal(t, want.ema200Ready, got.EMA200.Ready, "EMA200 readiness at candle %d", i)
		assert.Equal(t, want.atrReady, got.ATR14.Ready, "ATR14 readiness at candle %d", i)
		assert.InDelta(t, want.ema20, got.EMA20.Value, 1e-10, "EMA20 at candle %d", i)
		assert.InDelta(t, want.ema50, got.EMA50.Value, 1e-10, "EMA50 at candle %d", i)
		assert.InDelta(t, want.ema200, got.EMA200.Value, 1e-10, "EMA200 at candle %d", i)
		assert.InDelta(t, want.atr, got.ATR14.Value, 1e-10, "ATR14 at candle %d", i)
	}
}

func TestInvalidInputRejectedWithoutAdvancing(t *testing.T) {
	c := NewIndicatorCalculator()
	first := testCandle(0, 100, 101, 99, 100)
	_, err := c.Update(first)
	require.NoError(t, err)

	bad := testCandle(1, math.NaN(), 101, 99, 100)
	_, err = c.Update(bad)
	assert.Error(t, err)
	assert.Equal(t, 0, c.Current().CandleIndex, "invalid candle must not advance state")

	bad = testCandle(1, 100, 101, 99, 100)
	bad.Confirmed = false
	_, err = c.Update(bad)
	assert.Error(t, err)

	_, err = c.Update(first)
	assert.Error(t, err, "out-of-order candle should be rejected")
}

type referencePoint struct {
	ema20, ema50, ema200, atr                     float64
	ema20Ready, ema50Ready, ema200Ready, atrReady bool
}

// calculateReference independently calculates each series for comparison with
// the stateful implementation under test.
func calculateReference(rows []domain.Candle) []referencePoint {
	points := make([]referencePoint, len(rows))
	periods := []int{20, 50, 200}
	values, sums := make([]float64, len(periods)), make([]float64, len(periods))
	counts, ready := make([]int, len(periods)), make([]bool, len(periods))
	atr, atrSeedSum, atrSeedCount, atrReady := 0.0, 0.0, 0, false

	for i, candle := range rows {
		for j, period := range periods {
			if !ready[j] {
				sums[j] += candle.Close
				counts[j]++
				if counts[j] == period {
					values[j] = sums[j] / float64(period)
					ready[j] = true
				}
				continue
			}
			alpha := 2 / float64(period+1)
			values[j] = values[j] + alpha*(candle.Close-values[j])
		}

		if i > 0 {
			previousClose := rows[i-1].Close
			trueRange := math.Max(candle.High-candle.Low,
				math.Max(math.Abs(candle.High-previousClose), math.Abs(candle.Low-previousClose)))
			if !atrReady {
				atrSeedSum += trueRange
				atrSeedCount++
				if atrSeedCount == 14 {
					atr = atrSeedSum / 14
					atrReady = true
				}
			} else {
				atr += (trueRange - atr) / 14
			}
		}

		points[i] = referencePoint{
			ema20: values[0], ema50: values[1], ema200: values[2], atr: atr,
			ema20Ready: ready[0], ema50Ready: ready[1], ema200Ready: ready[2], atrReady: atrReady,
		}
	}
	return points
}

func testCandle(index int, open, high, low, close float64) domain.Candle {
	openTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(index) * 4 * time.Hour)
	return domain.Candle{OpenTime: openTime, Open: open, High: high, Low: low, Close: close, Confirmed: true}
}
