package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultIsValid(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("Default().Validate() error = %v", err)
	}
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
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRADER_INITIAL_CAPITAL", "15000")
	t.Setenv("TRADER_STRATEGY_EMA200_PERIOD", "210")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.InitialCapital != 15_000 {
		t.Errorf("InitialCapital = %v, want environment override 15000", cfg.InitialCapital)
	}
	if cfg.FeeRatePerSide != 0.003 {
		t.Errorf("FeeRatePerSide = %v, want YAML value 0.003", cfg.FeeRatePerSide)
	}
	if cfg.Strategy.EMACross.EMA20Period != 21 || cfg.Strategy.EMACross.EMA50Period != 55 {
		t.Errorf("EMA periods = (%d, %d), want YAML values (21, 55)", cfg.Strategy.EMACross.EMA20Period, cfg.Strategy.EMACross.EMA50Period)
	}
	if cfg.Strategy.EMACross.EMA200Period != 210 {
		t.Errorf("EMA200Period = %d, want environment override 210", cfg.Strategy.EMACross.EMA200Period)
	}
}

func TestLoadEnvironmentOnly(t *testing.T) {
	t.Setenv("TRADER_SLIPPAGE_PER_SIDE", "0.001")
	t.Setenv("TRADER_STRATEGY", "ema-cross")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load(\"\") error = %v", err)
	}
	if cfg.SlippagePerSide != 0.001 {
		t.Errorf("SlippagePerSide = %v, want 0.001", cfg.SlippagePerSide)
	}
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
			if _, err := Load(""); err == nil {
				t.Fatal("Load() error = nil, want invalid configuration error")
			}
		})
	}
}

func TestLoadReportsMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil || !strings.Contains(err.Error(), "load configuration") {
		t.Fatalf("Load() error = %v, want wrapped file read error", err)
	}
}
