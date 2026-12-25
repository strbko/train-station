package marketdata

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"train-station/internal/exchange/okx"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testStart = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

func TestDownloadSinglePage(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v5/public/instruments":
			assert.Equal(t, "SPOT", r.URL.Query().Get("instType"))
			assert.Equal(t, "BTC-EUR", r.URL.Query().Get("instId"))
			writeAPI(w, "0", "", instrumentData())
		case "/api/v5/market/history-candles":
			sawRequest = true
			assert.Equal(t, "100", r.URL.Query().Get("limit"))
			assert.Equal(t, "4H", r.URL.Query().Get("bar"))
			assert.Equal(t, strconv.FormatInt(testStart.Add(8*time.Hour).UnixMilli(), 10), r.URL.Query().Get("after"))
			writeAPI(w, "0", "", []any{apiRow(testStart.Add(4*time.Hour), "101", "1"), apiRow(testStart, "101", "1")})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	instrument, got, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(8*time.Hour))
	require.NoError(t, err)
	assert.True(t, sawRequest)
	assert.Equal(t, "BTC-EUR", instrument.ID)
	assert.Equal(t, "SPOT", instrument.Type)
	assert.Equal(t, "EUR", instrument.QuoteCurrency)
	require.Len(t, got, 2)
	assert.Equal(t, testStart, got[0].OpenTime)
	assert.Equal(t, testStart.Add(4*time.Hour), got[1].OpenTime)
	assert.Equal(t, 0.5, got[0].Volume)
	assert.True(t, got[0].Confirmed)
}

func TestDownloadPaginatesAndDeduplicatesMatchingBoundary(t *testing.T) {
	var historyCalls atomic.Int32
	var cursors []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v5/public/instruments" {
			writeAPI(w, "0", "", instrumentData())
			return
		}
		historyCalls.Add(1)
		cursors = append(cursors, r.URL.Query().Get("after"))
		assert.Equal(t, "100", r.URL.Query().Get("limit"))
		switch historyCalls.Load() {
		case 1:
			writeAPI(w, "0", "", []any{
				apiRow(testStart.Add(24*time.Hour), "101", "1"),
				apiRow(testStart.Add(20*time.Hour), "101", "1"),
				apiRow(testStart.Add(16*time.Hour), "101", "1"),
			})
			return
		case 2:
			writeAPI(w, "0", "", []any{
				apiRow(testStart.Add(16*time.Hour), "101", "1"),
				apiRow(testStart.Add(12*time.Hour), "101", "1"),
				apiRow(testStart.Add(8*time.Hour), "101", "1"),
			})
			return
		}
		writeAPI(w, "0", "", []any{
			apiRow(testStart.Add(8*time.Hour), "101", "1"),
			apiRow(testStart.Add(4*time.Hour), "101", "1"),
			apiRow(testStart, "101", "1"),
		})
	}))
	defer server.Close()

	_, got, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(28*time.Hour))
	require.NoError(t, err)
	assert.EqualValues(t, 3, historyCalls.Load())
	assert.Len(t, got, 7)
	require.Len(t, cursors, 3)
	assert.Equal(t, strconv.FormatInt(testStart.Add(16*time.Hour).UnixMilli(), 10), cursors[1])
	assert.Equal(t, strconv.FormatInt(testStart.Add(8*time.Hour).UnixMilli(), 10), cursors[2])
}

func TestDownloadRejectsInconsistentDuplicateBoundary(t *testing.T) {
	var historyCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v5/public/instruments" {
			writeAPI(w, "0", "", instrumentData())
			return
		}
		if historyCalls.Add(1) == 1 {
			writeAPI(w, "0", "", []any{apiRow(testStart.Add(8*time.Hour), "101", "1"), apiRow(testStart.Add(4*time.Hour), "101", "1")})
			return
		}
		writeAPI(w, "0", "", []any{apiRow(testStart.Add(4*time.Hour), "99", "1"), apiRow(testStart, "101", "1")})
	}))
	defer server.Close()
	_, _, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(12*time.Hour))
	require.ErrorContains(t, err, "inconsistent duplicate")
}

func TestDownloadEmptyAndUnavailableHistory(t *testing.T) {
	t.Run("empty history", func(t *testing.T) {
		server := instrumentAndHistoryServer(func(w http.ResponseWriter, _ *http.Request) {
			writeAPI(w, "0", "", []any{})
		})
		defer server.Close()
		_, _, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(8*time.Hour))
		require.ErrorContains(t, err, "no candle history")
	})

	t.Run("partial available range", func(t *testing.T) {
		var calls atomic.Int32
		server := instrumentAndHistoryServer(func(w http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) == 1 {
				writeAPI(w, "0", "", []any{apiRow(testStart.Add(4*time.Hour), "101", "1")})
				return
			}
			writeAPI(w, "0", "", []any{})
		})
		defer server.Close()
		_, got, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(12*time.Hour))
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, testStart.Add(4*time.Hour), got[0].OpenTime)
	})
}

func TestDownloadDropsIncompleteCandles(t *testing.T) {
	server := instrumentAndHistoryServer(func(w http.ResponseWriter, _ *http.Request) {
		writeAPI(w, "0", "", []any{apiRow(testStart.Add(4*time.Hour), "101", "0"), apiRow(testStart, "101", "1")})
	})
	defer server.Close()
	_, got, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(8*time.Hour))
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.True(t, got[0].Confirmed)
	assert.Equal(t, testStart, got[0].OpenTime)
}

func TestDownloadReportsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v5/public/instruments" {
			writeAPI(w, "51000", "Instrument does not exist", []any{})
			return
		}
		assert.Fail(t, "history request should not follow instrument API error")
	}))
	defer server.Close()
	_, _, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(4*time.Hour))
	require.ErrorContains(t, err, "API error 51000")
}

func TestDownloadRetriesOKXRateLimitCode(t *testing.T) {
	var instrumentCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v5/public/instruments" && instrumentCalls.Add(1) == 1 {
			writeAPI(w, "50011", "Rate limit reached", []any{})
			return
		}
		if r.URL.Path == "/api/v5/public/instruments" {
			writeAPI(w, "0", "", instrumentData())
			return
		}
		writeAPI(w, "0", "", []any{apiRow(testStart, "101", "1")})
	}))
	defer server.Close()
	_, got, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(4*time.Hour))
	require.NoError(t, err)
	assert.EqualValues(t, 2, instrumentCalls.Load())
	assert.Len(t, got, 1)
}

func TestDownloadRetriesHTTP429(t *testing.T) {
	var instrumentCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v5/public/instruments" && instrumentCalls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			http.Error(w, "rate limited", http.StatusTooManyRequests)
			return
		}
		if r.URL.Path == "/api/v5/public/instruments" {
			writeAPI(w, "0", "", instrumentData())
			return
		}
		writeAPI(w, "0", "", []any{apiRow(testStart, "101", "1")})
	}))
	defer server.Close()
	_, got, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(4*time.Hour))
	require.NoError(t, err)
	assert.EqualValues(t, 2, instrumentCalls.Load())
	assert.Len(t, got, 1)
}

func TestDownloadRejectsInvalidPayload(t *testing.T) {
	server := instrumentAndHistoryServer(func(w http.ResponseWriter, _ *http.Request) {
		writeAPI(w, "0", "", []any{[]string{"1704067200000", "100", "101"}})
	})
	defer server.Close()
	_, _, err := testClient(server).Download(context.Background(), "BTC-EUR", testStart, testStart.Add(4*time.Hour))
	require.ErrorContains(t, err, "field count")
}

func TestDownloadHonorsCanceledContext(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan error, 1)
	go func() {
		_, _, err := testClient(server).Download(ctx, "BTC-EUR", testStart, testStart.Add(4*time.Hour))
		finished <- err
	}()
	<-started
	cancel()
	assert.ErrorIs(t, <-finished, context.Canceled)
}

func testClient(server *httptest.Server) *Client {
	return NewClient(okx.NewClient(okx.ClientOptions{BaseURL: server.URL, MaxAttempts: 3, RetryDelay: time.Millisecond, MinRequestInterval: time.Millisecond}))
}

func instrumentAndHistoryServer(history http.HandlerFunc) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v5/public/instruments" {
			writeAPI(w, "0", "", instrumentData())
			return
		}
		history(w, r)
	}))
}

func instrumentData() []any {
	return []any{map[string]string{"instId": "BTC-EUR", "instType": "SPOT", "baseCcy": "BTC", "quoteCcy": "EUR", "state": "live"}}
}

func apiRow(at time.Time, closePrice, confirm string) []string {
	return []string{strconv.FormatInt(at.UnixMilli(), 10), "100", "102", "99", closePrice, "0.5", "50", "50", confirm}
}

func writeAPI(w http.ResponseWriter, code, message string, data any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{"code": code, "msg": message, "data": data}); err != nil {
		fmt.Fprintln(w, `{"code":"50000","msg":"test encode error","data":[]}`)
	}
}
