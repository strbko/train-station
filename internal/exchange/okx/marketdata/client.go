// Package marketdata implements OKX public-market endpoint operations on top
// of the reusable OKX REST client.
package marketdata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"time"

	"train-station/internal/candles"
	"train-station/internal/domain"
	"train-station/internal/exchange/okx"
)

const (
	pageSize          = 100
	okxSpotInstrument = "SPOT"
	okxLiveInstrument = "live"
	okxFourHourBar    = "4H"
	btcCurrency       = "BTC"
	eurCurrency       = "EUR"
)

const (
	apiTimestampField = iota
	apiOpenField
	apiHighField
	apiLowField
	apiCloseField
	apiBaseVolumeField
	apiQuoteVolumeField
	apiQuoteVolumeQuoteField
	apiConfirmField
	apiCandleFieldCount
	apiNumericFieldCount = apiConfirmField - apiOpenField
)

const (
	apiConfirmIncomplete = "0"
	apiConfirmComplete   = "1"
)

// Client implements OKX market-data operations using a shared REST client.
type Client struct {
	api *okx.Client
}

// NewClient creates a market-data client backed by api.
func NewClient(api *okx.Client) *Client {
	return &Client{api: api}
}

// Instrument contains the fields needed to verify BTC-EUR as live spot.
type Instrument struct {
	ID            string
	Type          string
	BaseCurrency  string
	QuoteCurrency string
	State         string
}

// Download verifies a live BTC-EUR SPOT instrument and retrieves its
// confirmed 4H candles in [start, end). Both boundaries must be UTC-aligned
// four-hour opening times.
func (c *Client) Download(ctx context.Context, symbol string, start, end time.Time) (Instrument, []domain.Candle, error) {
	if start.IsZero() || end.IsZero() || !start.Before(end) {
		return Instrument{}, nil, errors.New("download range must have nonzero start before end")
	}
	if !start.Equal(start.Truncate(candles.Interval)) || !end.Equal(end.Truncate(candles.Interval)) {
		return Instrument{}, nil, errors.New("download range boundaries must align to UTC four-hour boundaries")
	}
	instrument, err := c.VerifySpotInstrument(ctx, symbol)
	if err != nil {
		return Instrument{}, nil, err
	}
	data, err := c.historyCandles(ctx, symbol, start, end)
	if err != nil {
		return Instrument{}, nil, err
	}
	if err := candles.Validate(data); err != nil {
		return Instrument{}, nil, fmt.Errorf("validate downloaded candles: %w", err)
	}
	return instrument, data, nil
}

// VerifySpotInstrument checks that symbol is returned by the public SPOT
// instruments endpoint as a live BTC-EUR spot market.
func (c *Client) VerifySpotInstrument(ctx context.Context, symbol string) (Instrument, error) {
	query := url.Values{"instType": {okxSpotInstrument}, "instId": {symbol}}
	data, err := c.api.Get(ctx, "/api/v5/public/instruments", query)
	if err != nil {
		return Instrument{}, err
	}
	var rows []struct {
		ID    string `json:"instId"`
		Type  string `json:"instType"`
		Base  string `json:"baseCcy"`
		Quote string `json:"quoteCcy"`
		State string `json:"state"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return Instrument{}, fmt.Errorf("decode OKX instruments response: %w", err)
	}
	for _, row := range rows {
		if row.ID == symbol && row.Type == okxSpotInstrument && row.State == okxLiveInstrument && row.Base == btcCurrency && row.Quote == eurCurrency {
			return Instrument{ID: row.ID, Type: row.Type, BaseCurrency: row.Base, QuoteCurrency: row.Quote, State: row.State}, nil
		}
	}
	return Instrument{}, fmt.Errorf("OKX instrument %q is unavailable as a live BTC-EUR SPOT market", symbol)
}

func (c *Client) historyCandles(ctx context.Context, symbol string, start, end time.Time) ([]domain.Candle, error) {
	startMS, endMS := start.UnixMilli(), end.UnixMilli()
	byTimestamp, err := c.fetchHistory(ctx, symbol, startMS, endMS)
	if err != nil {
		return nil, err
	}
	ordered := confirmedCandlesInRange(byTimestamp, startMS, endMS)
	if len(ordered) == 0 {
		return nil, fmt.Errorf("OKX returned no confirmed candles for %s in requested range", symbol)
	}
	return toDomainCandles(ordered), nil
}

func (c *Client) fetchHistory(ctx context.Context, symbol string, startMS, endMS int64) (map[int64]apiCandle, error) {
	byTimestamp := make(map[int64]apiCandle)
	cursor := endMS

	for {
		page, err := c.fetchHistoryPage(ctx, symbol, cursor)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			if len(byTimestamp) == 0 {
				return nil, fmt.Errorf("OKX returned no candle history for %s in requested range", symbol)
			}
			return byTimestamp, nil
		}
		if err := addHistoryPage(byTimestamp, page); err != nil {
			return nil, err
		}

		oldest := oldestTimestamp(page)
		if oldest >= cursor {
			return nil, fmt.Errorf("OKX history pagination did not advance: oldest timestamp %d is not before cursor %d", oldest, cursor)
		}
		if oldest <= startMS {
			return byTimestamp, nil
		}
		cursor = oldest
	}
}

func (c *Client) fetchHistoryPage(ctx context.Context, symbol string, cursor int64) ([]apiCandle, error) {
	query := url.Values{
		"instId": {symbol},
		"bar":    {okxFourHourBar},
		"limit":  {strconv.Itoa(pageSize)},
		"after":  {strconv.FormatInt(cursor, 10)},
	}
	data, err := c.api.Get(ctx, "/api/v5/market/history-candles", query)
	if err != nil {
		return nil, err
	}
	return parseHistoryPage(data)
}

func parseHistoryPage(data []byte) ([]apiCandle, error) {
	var records [][]string
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("decode OKX history-candles response: %w", err)
	}

	page := make([]apiCandle, 0, len(records))
	for rowIndex, record := range records {
		candle, err := parseAPICandle(record)
		if err != nil {
			return nil, fmt.Errorf("OKX history-candles page row %d: %w", rowIndex+1, err)
		}
		page = append(page, candle)
	}
	return page, nil
}

func addHistoryPage(byTimestamp map[int64]apiCandle, page []apiCandle) error {
	for _, candle := range page {
		previous, exists := byTimestamp[candle.Timestamp]
		if exists && previous != candle {
			at := time.UnixMilli(candle.Timestamp).UTC().Format(time.RFC3339)
			return fmt.Errorf("inconsistent duplicate candle at %s across OKX history pages", at)
		}
		byTimestamp[candle.Timestamp] = candle
	}
	return nil
}

func oldestTimestamp(page []apiCandle) int64 {
	oldest := page[0].Timestamp
	for _, candle := range page[1:] {
		if candle.Timestamp < oldest {
			oldest = candle.Timestamp
		}
	}
	return oldest
}

func confirmedCandlesInRange(byTimestamp map[int64]apiCandle, startMS, endMS int64) []apiCandle {
	ordered := make([]apiCandle, 0, len(byTimestamp))
	for timestamp, candle := range byTimestamp {
		if timestamp < startMS || timestamp >= endMS || !candle.Confirmed {
			continue
		}
		ordered = append(ordered, candle)
	}
	sortAPICandles(ordered)
	return ordered
}

func toDomainCandles(rows []apiCandle) []domain.Candle {
	result := make([]domain.Candle, 0, len(rows))
	for _, candle := range rows {
		result = append(result, domain.Candle{
			OpenTime:  time.UnixMilli(candle.Timestamp).UTC(),
			Open:      candle.Open,
			High:      candle.High,
			Low:       candle.Low,
			Close:     candle.Close,
			Volume:    candle.Volume,
			Confirmed: true,
		})
	}
	return result
}

type apiCandle struct {
	Timestamp    int64
	Open         float64
	High         float64
	Low          float64
	Close        float64
	Volume       float64
	VolumeQuote  float64
	VolumeQuote2 float64
	Confirmed    bool
}

func parseAPICandle(row []string) (apiCandle, error) {
	if len(row) != apiCandleFieldCount {
		return apiCandle{}, fmt.Errorf("invalid candle field count %d, want %d", len(row), apiCandleFieldCount)
	}
	ts, err := strconv.ParseInt(row[apiTimestampField], 10, 64)
	if err != nil {
		return apiCandle{}, fmt.Errorf("invalid candle timestamp %q: %w", row[apiTimestampField], err)
	}
	values := [apiNumericFieldCount]float64{}
	for field := apiOpenField; field < apiConfirmField; field++ {
		valueIndex := field - apiOpenField
		values[valueIndex], err = strconv.ParseFloat(row[field], 64)
		if err != nil || math.IsNaN(values[valueIndex]) || math.IsInf(values[valueIndex], 0) {
			return apiCandle{}, fmt.Errorf("invalid candle numeric field %d %q", field, row[field])
		}
	}
	for field := apiBaseVolumeField; field < apiConfirmField; field++ {
		if values[field-apiOpenField] < 0 {
			return apiCandle{}, fmt.Errorf("negative candle volume field %d", field)
		}
	}
	if row[apiConfirmField] != apiConfirmIncomplete && row[apiConfirmField] != apiConfirmComplete {
		return apiCandle{}, fmt.Errorf("invalid candle confirmation flag %q", row[apiConfirmField])
	}
	return apiCandle{
		Timestamp:    ts,
		Open:         values[apiOpenField-apiOpenField],
		High:         values[apiHighField-apiOpenField],
		Low:          values[apiLowField-apiOpenField],
		Close:        values[apiCloseField-apiOpenField],
		Volume:       values[apiBaseVolumeField-apiOpenField],
		VolumeQuote:  values[apiQuoteVolumeField-apiOpenField],
		VolumeQuote2: values[apiQuoteVolumeQuoteField-apiOpenField],
		Confirmed:    row[apiConfirmField] == apiConfirmComplete,
	}, nil
}

func sortAPICandles(rows []apiCandle) {
	sort.Slice(rows, func(i, j int) bool { return rows[i].Timestamp < rows[j].Timestamp })
}
