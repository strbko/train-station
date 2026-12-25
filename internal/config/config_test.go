package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultIsValid(t *testing.T) {
	require.NoError(t, Default().Validate())
}

func TestLoadYAMLAndEnvironmentOverrides(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	contents := `instrument: BTC-EUR
candle_interval: 4h
initial_capital: 12000
fee_rate_per_side: 0.003
strategy:
  name: ema-cross
  ema_cross:
    ema20_period: 21
    ema50_period: 55
`
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	t.Setenv("TRADER_INITIAL_CAPITAL", "15000")
	t.Setenv("TRADER_STRATEGY_EMA200_PERIOD", "210")

	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 15_000.0, cfg.InitialCapital)
	assert.Equal(t, 0.003, cfg.FeeRatePerSide)
	assert.Equal(t, 21, cfg.Strategy.EMACross.EMA20Period)
	assert.Equal(t, 55, cfg.Strategy.EMACross.EMA50Period)
	assert.Equal(t, 210, cfg.Strategy.EMACross.EMA200Period)
}

func TestLoadEnvironmentOnly(t *testing.T) {
	t.Setenv("TRADER_SLIPPAGE_PER_SIDE", "0.001")
	t.Setenv("TRADER_STRATEGY", "ema-cross")

	cfg, err := Load("")
	require.NoError(t, err)
	assert.Equal(t, 0.001, cfg.SlippagePerSide)
}

func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name string
		set  func(*testing.T)
	}{
		{"unsupported instrument", func(t *testing.T) { t.Setenv("TRADER_INSTRUMENT", "ETH-EUR") }},
		{"unsupported interval", func(t *testing.T) { t.Setenv("TRADER_CANDLE_INTERVAL", "1h") }},
		{"unordered EMA periods", func(t *testing.T) { t.Setenv("TRADER_STRATEGY_EMA50_PERIOD", "20") }},
		{"invalid risk fraction", func(t *testing.T) { t.Setenv("TRADER_RISK_FRACTION", "1.1") }},
		{"negative fee", func(t *testing.T) { t.Setenv("TRADER_FEE_RATE_PER_SIDE", "-0.01") }},
		{"unknown strategy", func(t *testing.T) { t.Setenv("TRADER_STRATEGY", "unknown") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.set(t)
			_, err := Load("")
			require.Error(t, err)
		})
	}
}

func TestLoadReportsMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.ErrorContains(t, err, "load configuration")
}
