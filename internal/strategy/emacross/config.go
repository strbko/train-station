// Package emacross contains settings specific to the EMA crossover strategy.
// Strategy behavior will be implemented here in a later milestone.
package emacross

import (
	"errors"
	"fmt"
	"math"
)

// Config defines the indicator periods and initial protective stop for this
// strategy. It is intentionally independent of application-wide settings.
type Config struct {
	EMA20Period     int     `yaml:"ema20_period" env:"TRADER_STRATEGY_EMA20_PERIOD"`
	EMA50Period     int     `yaml:"ema50_period" env:"TRADER_STRATEGY_EMA50_PERIOD"`
	EMA200Period    int     `yaml:"ema200_period" env:"TRADER_STRATEGY_EMA200_PERIOD"`
	ATRPeriod       int     `yaml:"atr_period" env:"TRADER_STRATEGY_ATR_PERIOD"`
	StopATRMultiple float64 `yaml:"stop_atr_multiple" env:"TRADER_STRATEGY_STOP_ATR_MULTIPLE"`
}

// DefaultConfig returns the parameters defined in the initial strategy spec.
func DefaultConfig() Config {
	return Config{
		EMA20Period:     20,
		EMA50Period:     50,
		EMA200Period:    200,
		ATRPeriod:       14,
		StopATRMultiple: 2,
	}
}

// Validate checks that the strategy parameters are positive and ordered.
func (c Config) Validate() error {
	var problems []error
	if c.EMA20Period <= 0 || c.EMA50Period <= c.EMA20Period || c.EMA200Period <= c.EMA50Period {
		problems = append(problems, errors.New("EMA periods must be positive and strictly increasing"))
	}
	if c.ATRPeriod <= 0 {
		problems = append(problems, errors.New("ATR period must be positive"))
	}
	if c.StopATRMultiple <= 0 || math.IsNaN(c.StopATRMultiple) || math.IsInf(c.StopATRMultiple, 0) {
		problems = append(problems, errors.New("stop ATR multiple must be finite and positive"))
	}
	if len(problems) != 0 {
		return fmt.Errorf("invalid strategy configuration: %w", errors.Join(problems...))
	}
	return nil
}
