package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

const (
	clientMaxBackoff = 30 * time.Second
	clientMinBackoff = 1 * time.Second
	clientMaxRetries = 4

	// Per-attempt limit. Without one, a request to a firewall that stops
	// answering waits forever. Reconfigure calls can take tens of seconds,
	// so keep this generous.
	clientRequestTimeout = 180 * time.Second
)

var clientMutexKey = "OPNSENSE"

type Client struct {
	client *retryablehttp.Client
	opts   Options
}

type Options struct {
	Uri           string
	APIKey        string
	APISecret     string
	AllowInsecure bool

	// Retries
	MaxBackoff int64
	MinBackoff int64
	MaxRetries int64

	// RequestTimeout is the per-attempt timeout in seconds (default 180).
	// A request that times out is not retried: OPNsense may already have
	// applied it, and repeating an add would create a duplicate.
	RequestTimeout int64

	Logger *log.Logger
}

func NewClient(options Options) *Client {
	httpClient := retryablehttp.NewClient()
	if options.Logger != nil {
		httpClient.Logger = options.Logger
	}
	client := &Client{
		client: httpClient,
		opts:   options,
	}

	// Configure HTTP client
	client.client.HTTPClient.Transport = &http.Transport{
		Proxy:           http.ProxyFromEnvironment,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: options.AllowInsecure},
	}

	//   Set defaults for retries
	client.client.RetryWaitMax = clientMaxBackoff
	client.client.RetryWaitMin = clientMinBackoff
	client.client.RetryMax = clientMaxRetries

	//   Override defaults for retries, if set
	if options.MaxBackoff != 0 {
		client.client.RetryWaitMax = time.Duration(options.MaxBackoff) * time.Second
	}
	if options.MinBackoff != 0 {
		client.client.RetryWaitMin = time.Duration(options.MinBackoff) * time.Second
	}
	if options.MaxRetries != 0 {
		client.client.RetryMax = int(options.MaxRetries)
	}

	client.client.HTTPClient.Timeout = clientRequestTimeout
	if options.RequestTimeout != 0 {
		client.client.HTTPClient.Timeout = time.Duration(options.RequestTimeout) * time.Second
	}
	client.client.CheckRetry = noRetryOnTimeout

	return client
}

// noRetryOnTimeout keeps retryablehttp's default policy (retry connection
// errors, 429 and 5xx) but gives up when an attempt timed out, because the
// firewall may have processed it.
func noRetryOnTimeout(ctx context.Context, resp *http.Response, err error) (bool, error) {
	var netErr net.Error
	if err != nil && errors.As(err, &netErr) && netErr.Timeout() {
		return false, err
	}
	return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
}

// Requests

func (c *Client) getAuth() string {
	auth := c.opts.APIKey + ":" + c.opts.APISecret
	return base64.StdEncoding.EncodeToString([]byte(auth))
}

func (c *Client) doRequest(ctx context.Context, method, endpoint string, body any, resp any) error {

	// set logger
	var logger *log.Logger
	if c.opts.Logger != nil {
		logger = c.opts.Logger
	} else {
		logger = log.Default()
	}

	// Create IO readers
	var bodyReader io.Reader
	if body != nil {
		// Marshal body into bytes
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return err
		}

		// Convert body bytes into reader
		bodyReader = bytes.NewReader(bodyBytes)
	}

	// Create request
	req, err := retryablehttp.NewRequestWithContext(ctx, method, fmt.Sprintf("%s/api%s", c.opts.Uri, endpoint), bodyReader)
	if err != nil {
		return err
	}

	// Add headers
	req.Header.Add("Authorization", fmt.Sprintf("Basic %s", c.getAuth()))
	if body != nil {
		req.Header.Add("Content-Type", "application/json")
	}

	// Log request
	reqCopy := req.Clone(req.Context())
	reqCopy.Header.Set("Authorization", "****************")

	dReq, _ := httputil.DumpRequest(reqCopy, true)
	logger.Println(fmt.Sprintf("\n%s\n", string(dReq)))

	// Do request
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	// Log response
	dRes, _ := httputil.DumpResponse(res, true)
	logger.Println(ctx, fmt.Sprintf("\n%s\n", string(dRes)))

	// Check for 200
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status code non-200; status code %d", res.StatusCode)
	}

	// Unmarshal resp JSON data to struct
	err = json.NewDecoder(res.Body).Decode(resp)
	if err != nil {
		return err
	}

	return nil
}

// ReconfigureService applies the configuration of the service at endpoint.
// It holds the global mutex, like the CRUD and RPC helpers: OPNsense doesn't
// serialise service actions, and concurrent reconfigures can start a second
// daemon that a later stop never reaches.
func (c *Client) ReconfigureService(ctx context.Context, endpoint string) error {
	return withMutex(ctx, func() error { return c.reconfigureService(ctx, endpoint) })
}

// reconfigureService is ReconfigureService for callers that already hold the mutex.
func (c *Client) reconfigureService(ctx context.Context, endpoint string) error {
	// Handle services without a reconfigure endpoint
	if endpoint == "" {
		return nil
	}

	// Send reconfigure request to OPNsense
	respJson := &struct {
		Status    string `json:"status,omitempty"`
		Result    string `json:"result,omitempty"`
		StatusMsg string `json:"status_msg,omitempty"`
	}{}
	err := c.doRequest(ctx, "POST", endpoint, nil, respJson)
	if err != nil {
		return err
	}

	// Since os-wireguard's reconfigure returns {"result":"ok"}, handle both cases
	status := ""
	if respJson.Status != "" {
		status = respJson.Status
	} else if respJson.Result != "" {
		status = respJson.Result
	} else {
		return errors.New("reconfigure returned with unknown status response")
	}

	// Validate service restarted correctly
	status = cases.Lower(language.English).String(
		strings.TrimSpace(status),
	)
	if status != "ok" {
		if stopFailedOnDisabledService(respJson.StatusMsg) {
			// The configuration was saved and the service is meant to be
			// stopped; see stopFailedOnDisabledService.
			return nil
		}
		if respJson.StatusMsg != "" {
			return fmt.Errorf("reconfigure failed. status: %s: %s", status, respJson.StatusMsg)
		}
		return fmt.Errorf("reconfigure failed. status: %s", status)
	}

	if base, ok := ensureRunningAfterReconfigure[endpoint]; ok {
		return c.ensureRunning(ctx, base)
	}
	return nil
}

// ensureRunningAfterReconfigure maps reconfigure endpoints to the service base
// whose status is checked afterwards. Unbound's reconfigure returns "ok" once its
// stop and start commands return, and a cycle that follows another closely can
// leave the daemon stopped (browningluke/terraform-provider-opnsense#163).
var ensureRunningAfterReconfigure = map[string]string{
	"/unbound/service/reconfigure": "/unbound/service",
}

// Polling for a stopped service; variables so tests can shorten them.
var (
	serviceStatusPolls        = 10
	serviceStatusPollInterval = time.Second
)

// ensureRunning waits until the service at base is no longer "stopped" ("running",
// or "disabled" when it is switched off), starting it once if it stays stopped.
func (c *Client) ensureRunning(ctx context.Context, base string) error {
	status := ""
	for attempt := 0; attempt < 2; attempt++ {
		if attempt == 1 {
			if err := c.doRequest(ctx, "POST", base+"/start", nil, &struct{}{}); err != nil {
				return fmt.Errorf("%s stopped after reconfigure, and start failed: %w", base, err)
			}
		}
		for i := 0; i < serviceStatusPolls; i++ {
			resp := &struct {
				Status string `json:"status"`
			}{}
			if err := c.doRequest(ctx, "GET", base+"/status", nil, resp); err != nil {
				return err
			}
			if status = resp.Status; status != "stopped" {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(serviceStatusPollInterval):
			}
		}
	}
	return fmt.Errorf("%s is still %s after reconfigure and a start", base, status)
}

// stopFailedOnDisabledService reports whether a failed reconfigure only
// failed to stop the service. Since OPNsense 26.7.6 (core bed9f788f),
// reconfigure returns status "failed" with `Service "x" failed to stop.` when
// the service is disabled and its stop command errors, which happens when it
// was not running (e.g. IPsec before it is enabled). When the service is
// enabled, the start/reload result replaces the stop result, so this message
// only appears for a disabled service that is, correctly, not running.
func stopFailedOnDisabledService(msg string) bool {
	return strings.HasSuffix(strings.TrimSpace(msg), "failed to stop.")
}
