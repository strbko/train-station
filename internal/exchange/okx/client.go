// Package okx provides a reusable REST client for the OKX V5 API.
package okx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"golang.org/x/time/rate"
)

const (
	// EuropeRESTBaseURL is the documented EEA REST API host.
	EuropeRESTBaseURL = "https://eea.okx.com"
	requestTimeout    = 15 * time.Second
	requestSpacing    = 110 * time.Millisecond
	requestBurst      = 1
	defaultAttempts   = 3
	defaultRetryDelay = 150 * time.Millisecond
	maxRetryWait      = 2 * time.Second
	maxResponseBytes  = 8 << 20
	okxSuccessCode    = "0"
	okxRateLimitCode  = "50011"
)

// ClientOptions configures the shared REST transport. BaseURL can point to an
// httptest.Server in tests. A nil HTTPClient gets a bounded-timeout client.
type ClientOptions struct {
	BaseURL    string
	HTTPClient *http.Client
	// MaxAttempts includes the initial GET attempt and all retries.
	MaxAttempts int
	// RetryDelay is the minimum retry backoff used by retryablehttp.
	RetryDelay time.Duration
	// MinRequestInterval paces every transport attempt, including retries.
	MinRequestInterval time.Duration
}

// Client sends generic requests to the OKX V5 REST API. It does not add
// authentication; authenticated endpoint support can be added when required.
type Client struct {
	baseURL   string
	http      *http.Client
	retryable *retryablehttp.Client
}

type apiEnvelope struct {
	Code string          `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

// NewClient creates an OKX REST client. An empty base URL selects the official
// EEA domain. GET requests use bounded retries; POST requests are sent once.
func NewClient(options ClientOptions) *Client {
	baseURL := strings.TrimRight(options.BaseURL, "/")
	if baseURL == "" {
		baseURL = EuropeRESTBaseURL
	}
	httpClient := &http.Client{Timeout: requestTimeout}
	if options.HTTPClient != nil {
		clientCopy := *options.HTTPClient
		if clientCopy.Timeout <= 0 {
			clientCopy.Timeout = requestTimeout
		}
		httpClient = &clientCopy
	}
	attempts := options.MaxAttempts
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	retryDelay := options.RetryDelay
	if retryDelay <= 0 {
		retryDelay = defaultRetryDelay
	}
	interval := options.MinRequestInterval
	if interval <= 0 {
		interval = requestSpacing
	}
	baseTransport := httpClient.Transport
	if baseTransport == nil {
		baseTransport = http.DefaultTransport
	}
	httpClient.Transport = &rateLimitedTransport{
		base:    baseTransport,
		limiter: rate.NewLimiter(rate.Every(interval), requestBurst),
	}

	retryClient := retryablehttp.NewClient()
	retryClient.HTTPClient = httpClient
	retryClient.Logger = nil
	retryClient.RetryMax = attempts - 1
	retryClient.RetryWaitMin = retryDelay
	retryClient.RetryWaitMax = max(maxRetryWait, retryDelay)
	retryClient.CheckRetry = checkRetry
	retryClient.Backoff = retryablehttp.RateLimitLinearJitterBackoff
	retryClient.ErrorHandler = retryablehttp.PassthroughErrorHandler
	return &Client{baseURL: baseURL, http: httpClient, retryable: retryClient}
}

// Get performs a generic GET request and returns the decoded OKX data field.
// The request is retried for transport failures and rate limits.
func (c *Client) Get(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	endpoint, err := c.endpoint(path, query)
	if err != nil {
		return nil, err
	}
	req, err := retryablehttp.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create OKX GET request: %w", err)
	}
	resp, err := c.retryable.Do(req)
	if err != nil {
		closeResponse(resp)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("OKX GET %s failed: %w", path, err)
	}
	return decodeResponse(resp, http.MethodGet, path)
}

// Post performs a generic JSON POST request and returns the decoded OKX data
// field. It is not retried because the operation may have side effects.
func (c *Client) Post(ctx context.Context, path string, query url.Values, body any) (json.RawMessage, error) {
	endpoint, err := c.endpoint(path, query)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode OKX POST body: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("create OKX POST request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		closeResponse(resp)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("OKX POST %s failed: %w", path, err)
	}
	return decodeResponse(resp, http.MethodPost, path)
}

func (c *Client) endpoint(path string, query url.Values) (string, error) {
	if !strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("OKX API path %q must start with /", path)
	}
	endpoint := c.baseURL + path
	if encoded := query.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	return endpoint, nil
}

func decodeResponse(resp *http.Response, method, path string) (json.RawMessage, error) {
	if resp == nil {
		return nil, fmt.Errorf("OKX %s %s returned no HTTP response", method, path)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, err := readResponseBody(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("read OKX HTTP %d response: %w", resp.StatusCode, err)
		}
		return nil, fmt.Errorf("OKX %s %s returned HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	body, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read OKX response: %w", err)
	}
	var envelope apiEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode OKX response for %s: %w", path, err)
	}
	if envelope.Code != okxSuccessCode {
		return nil, fmt.Errorf("OKX %s %s API error %s: %s", method, path, envelope.Code, envelope.Msg)
	}
	return envelope.Data, nil
}

func checkRetry(ctx context.Context, resp *http.Response, requestErr error) (bool, error) {
	retry, err := retryablehttp.ErrorPropagatedRetryPolicy(ctx, resp, requestErr)
	if retry || err != nil || resp == nil {
		return retry, err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return true, nil
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return false, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return false, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	var envelope apiEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return false, nil
	}
	return envelope.Code == okxRateLimitCode, nil
}

func readResponseBody(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("response exceeds %d bytes", maxResponseBytes)
	}
	return data, nil
}

func closeResponse(resp *http.Response) {
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
}

type rateLimitedTransport struct {
	base    http.RoundTripper
	limiter *rate.Limiter
}

func (t *rateLimitedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := t.limiter.Wait(request.Context()); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(request)
}

func (t *rateLimitedTransport) CloseIdleConnections() {
	if transport, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		transport.CloseIdleConnections()
	}
}
