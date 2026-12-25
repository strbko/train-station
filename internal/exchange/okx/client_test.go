package okx

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetUsesGenericRequestAndReturnsData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/v5/public/test", r.URL.Path)
		assert.Equal(t, "BTC-EUR", r.URL.Query().Get("instId"))
		_, _ = io.WriteString(w, `{"code":"0","msg":"","data":[{"value":7}]}`)
	}))
	defer server.Close()

	data, err := testRESTClient(server).Get(context.Background(), "/api/v5/public/test", url.Values{"instId": {"BTC-EUR"}})
	require.NoError(t, err)
	var rows []struct {
		Value int `json:"value"`
	}
	require.NoError(t, json.Unmarshal(data, &rows))
	require.Len(t, rows, 1)
	assert.Equal(t, 7, rows[0].Value)
}

func TestPostSendsJSONWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.JSONEq(t, `{"instrument":"BTC-EUR","size":"0.01"}`, string(body))
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, "rate limited")
	}))
	defer server.Close()

	_, err := testRESTClient(server).Post(context.Background(), "/api/v5/trade/test", nil, map[string]string{
		"instrument": "BTC-EUR",
		"size":       "0.01",
	})
	require.ErrorContains(t, err, "HTTP 429")
	assert.EqualValues(t, 1, calls.Load())
}

func TestClientRejectsRelativeAPIPath(t *testing.T) {
	client := NewClient(ClientOptions{MinRequestInterval: time.Millisecond})
	_, err := client.Get(context.Background(), "api/v5/public/test", nil)
	require.Error(t, err)
}

func testRESTClient(server *httptest.Server) *Client {
	return NewClient(ClientOptions{
		BaseURL:            server.URL,
		MaxAttempts:        3,
		RetryDelay:         time.Millisecond,
		MinRequestInterval: time.Millisecond,
	})
}
