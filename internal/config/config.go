// Package config loads and validates application settings from YAML and the
// environment. Strategy-specific settings live with their strategy package.
package config

import (
	"errors"
	"fmt"
	"math"

	"github.com/ilyakaznacheev/cleanenv"

	"train-station/internal/strategy/emacross"
)

// Config contains application-wide trading settings and the selected
// strategy's settings. Rates are fractions (0.002 means 0.20%) per side.
type Config struct {
	Instrument       string         `yaml:"instrument" env:"TRADER_INSTRUMENT"`
	CandleInterval   string         `yaml:"candle_interval" env:"TRADER_CANDLE_INTERVAL"`
	InitialCapital   float64        `yaml:"initial_capital" env:"TRADER_INITIAL_CAPITAL"`
	RiskFraction     float64        `yaml:"risk_fraction" env:"TRADER_RISK_FRACTION"`
	MaxNotionalRatio float64        `yaml:"max_notional_ratio" env:"TRADER_MAX_NOTIONAL_RATIO"`
	FeeRatePerSide   float64        `yaml:"fee_rate_per_side" env:"TRADER_FEE_RATE_PER_SIDE"`
	SlippagePerSide  float64        `yaml:"slippage_per_side" env:"TRADER_SLIPPAGE_PER_SIDE"`
	Strategy         StrategyConfig `yaml:"strategy"`
}

// StrategyConfig selects a strategy and contains its isolated parameter
// section. A future strategy should own its settings in its own package.
type StrategyConfig struct {
	Name     string          `yaml:"name" env:"TRADER_STRATEGY"`
	EMACross emacross.Config `yaml:"ema_cross"`
}

// Default returns safe settings for the initial BTC-EUR EMA crossover setup.
func Default() Config {
	return Config{
		Instrument:       "BTC-EUR",
		CandleInterval:   "4h",
		InitialCapital:   10_000,
		RiskFraction:     0.01,
		MaxNotionalRatio: 0.40,
		FeeRatePerSide:   0.002,
		SlippagePerSide:  0,
		Strategy: StrategyConfig{
			Name:     "ema-cross",
			EMACross: emacross.DefaultConfig(),
		},
	}
}

// Load starts with safe defaults, reads path when nonempty, and then applies
// environment overrides. An empty path loads environment variables only.
func Load(path string) (Config, error) {
	cfg := Default()
	var err error
	if path == "" {
		err = cleanenv.ReadEnv(&cfg)
	} else {
		err = cleanenv.ReadConfig(path, &cfg)
	}
	if err != nil {
		return Config{}, fmt.Errorf("load configuration: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks application-wide values and the selected strategy settings.
func (c Config) Validate() error {
	var problems []error
	if c.Instrument != "BTC-EUR" {
		problems = append(problems, errors.New("instrument must be BTC-EUR"))
	}
	if c.CandleInterval != "4h" {
		problems = append(problems, errors.New("candle interval must be 4h"))
	}
	if !finitePositive(c.InitialCapital) {
		problems = append(problems, errors.New("initial capital must be finite and positive"))
	}
	if !finiteInRange(c.RiskFraction, 0, 1, false) {
		problems = append(problems, errors.New("risk fraction must be finite and in (0, 1]"))
	}
	if !finiteInRange(c.MaxNotionalRatio, 0, 1, false) {
		problems = append(problems, errors.New("maximum notional ratio must be finite and in (0, 1]"))
	}
	if !finiteInRange(c.FeeRatePerSide, 0, 1, true) {
		problems = append(problems, errors.New("fee rate per side must be finite and in [0, 1)"))
	}
	if !finiteInRange(c.SlippagePerSide, 0, 1, true) {
		problems = append(problems, errors.New("slippage per side must be finite and in [0, 1)"))
	}
	switch c.Strategy.Name {
	case "ema-cross":
		if err := c.Strategy.EMACross.Validate(); err != nil {
			problems = append(problems, fmt.Errorf("ema-cross strategy: %w", err))
		}
	default:
		problems = append(problems, fmt.Errorf("unsupported strategy %q", c.Strategy.Name))
	}
	if len(problems) != 0 {
		return fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}
	return nil
}

func finitePositive(v float64) bool {
	return v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func finiteInRange(v, min, max float64, includeMin bool) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) || v >= max {
		return false
	}
	if includeMin {
		return v >= min
	}
	return v > min
}
