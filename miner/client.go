package miner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Identity describes the Twitch account a token belongs to.
type Identity struct {
	UserID   string `json:"user_id"`
	Login    string `json:"login"`
	ClientID string `json:"client_id"`
}

// ErrInvalidToken reports a token Twitch rejected or that belongs to another
// client.
var ErrInvalidToken = errors.New("twitch token is invalid")

// ErrUnauthorized reports a request Twitch answered with 401, which means the
// stored token no longer works and a new cookie jar is needed.
var ErrUnauthorized = errors.New("twitch token rejected")

// Client calls Twitch on behalf of one account. It is safe for concurrent use.
type Client struct {
	http         *http.Client
	limiter      *Limiter
	mediaLimiter *Limiter
	token        string
	clientID     string
	userAgent    string
	sessionID    string
	deviceID     string

	// Endpoints are fields so tests can point them at a local server.
	ValidateURL string
	gqlURL      string
	usherURL    string

	// OAuth endpoints for the device login and the token revoke.
	DeviceCodeURL string
	TokenURL      string
	RevokeURL     string

	identity Identity
}

// ClientOptions configures a Client.
type ClientOptions struct {
	// HTTPClient overrides the network client, for tests.
	HTTPClient *http.Client
	// ClientID overrides the Twitch client ID.
	ClientID string
	// UserAgent overrides the request user agent.
	UserAgent string
	// DeviceID overrides the device ID Twitch sees; a random one is used
	// when empty.
	DeviceID string
	// ConnectionQuality scales the request timeouts from 1 (fast) to 6
	// (patient). It mirrors the upstream miner's setting.
	ConnectionQuality int
	// Proxy sends every request through a proxy, such as
	// http://127.0.0.1:7890 or socks5://127.0.0.1:1080. Empty uses the
	// environment proxy.
	Proxy string
}

// NewClient returns a client for the given OAuth token. Call Validate before
// other calls.
func NewClient(token string, opts ClientOptions) *Client {
	httpClient := opts.HTTPClient
	if httpClient == nil {
		quality := opts.ConnectionQuality
		if quality < 1 {
			quality = 1
		}

		if quality > 6 {
			quality = 6
		}

		httpClient = &http.Client{
			Timeout: time.Duration(10*quality) * time.Second,
			Transport: &http.Transport{
				Proxy: proxyFunc(opts.Proxy),
				DialContext: (&net.Dialer{
					Timeout:   time.Duration(5*quality) * time.Second,
					KeepAlive: 30 * time.Second,
				}).DialContext,
				MaxIdleConnsPerHost: 10,
			},
		}
	}

	clientID := opts.ClientID
	if clientID == "" {
		clientID = DefaultClientID
	}

	userAgent := opts.UserAgent
	if userAgent == "" {
		userAgent = AndroidUserAgent
	}

	return &Client{
		http:         httpClient,
		limiter:      NewLimiter(5),
		mediaLimiter: NewLimiter(20),
		token:        token,
		clientID:     clientID,
		userAgent:    userAgent,
		sessionID:    randomNonce(16),
		deviceID:     deviceIDFromOptions(opts),
		ValidateURL:  "https://id.twitch.tv/oauth2/validate",
		gqlURL:       "https://gql.twitch.tv/gql",
		usherURL:     "https://usher.ttvnw.net/api/channel/hls/",

		DeviceCodeURL: "https://id.twitch.tv/oauth2/device",
		TokenURL:      "https://id.twitch.tv/oauth2/token",
		RevokeURL:     "https://id.twitch.tv/oauth2/revoke",
	}
}

// firstPartyClients are the Twitch clients whose tokens this miner accepts. A
// token is a bearer credential: Twitch honours it in GraphQL whatever client
// minted it, so the choice only decides which app the person signed in with.
// The web client and the Android app are here beside the two this miner asks
// with, because a pasted jar came from one of them.
const webClientID = "kimne78kx3ncx6brgo4mv6wki5h1ko"

var firstPartyClients = map[string]bool{
	DefaultClientID: true, // the Android app, which GraphQL asks as
	deviceClientID:  true, // the mobile web client, which the device login asks as
	webClientID:     true, // the web client, which a pasted jar comes from
}

// NewDeviceID returns a fresh device ID. The application persists the first
// one, so Twitch keeps seeing the same device across restarts.
func NewDeviceID() string {
	return randomUUID()
}

// proxyFunc returns the proxy a request should use: the configured one when
// set, else the environment's.
func proxyFunc(configured string) func(*http.Request) (*url.URL, error) {
	if configured == "" {
		return http.ProxyFromEnvironment
	}

	parsed, err := url.Parse(configured)
	if err != nil {
		return http.ProxyFromEnvironment
	}

	return http.ProxyURL(parsed)
}

// ProxyDialer returns the proxy a websocket dialer should use.
func ProxyDialer(configured string) func(*http.Request) (*url.URL, error) {
	return proxyFunc(configured)
}

// deviceIDFromOptions uses the given device ID, or a random one, which Twitch
// accepts for a fresh session.
func deviceIDFromOptions(opts ClientOptions) string {
	if opts.DeviceID != "" {
		return opts.DeviceID
	}

	return randomUUID()
}

// randomNonce returns n random lowercase hex characters.
func randomNonce(n int) string {
	buf := make([]byte, (n+1)/2)
	if _, err := rand.Read(buf); err != nil {
		return strings.Repeat("0", n)
	}

	return hex.EncodeToString(buf)[:n]
}

// randomUUID returns a version 4 UUID in the canonical form.
func randomUUID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}

	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

// setCommonHeaders adds the client identification the Twitch apps send.
func (c *Client) setCommonHeaders(req *http.Request) {
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Client-Id", c.clientID)
	req.Header.Set("Client-Session-Id", c.sessionID)
	req.Header.Set("X-Device-Id", c.deviceID)
	req.Header.Set("Accept-Language", "en-US")
}

// Identity returns the account found by Validate.
func (c *Client) Identity() Identity { return c.identity }

// Token returns the OAuth token, which the websocket needs to subscribe. The
// caller must not log it.
func (c *Client) Token() string { return c.token }

// Validate checks the token with the OAuth validate endpoint and records the
// account it belongs to.
func (c *Client) Validate(ctx context.Context) (Identity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.ValidateURL, nil)
	if err != nil {
		return Identity{}, err
	}

	req.Header.Set("Authorization", "OAuth "+c.token)

	res, err := c.http.Do(req)
	if err != nil {
		return Identity{}, fmt.Errorf("validate token: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return Identity{}, fmt.Errorf("read validate response: %w", err)
	}

	if res.StatusCode == http.StatusUnauthorized {
		return Identity{}, ErrInvalidToken
	}

	if res.StatusCode != http.StatusOK {
		return Identity{}, fmt.Errorf("validate token: unexpected status %d", res.StatusCode)
	}

	var identity Identity
	if err := json.Unmarshal(body, &identity); err != nil {
		return Identity{}, fmt.Errorf("decode validate response: %w", err)
	}

	// Twitch accepts a token from any first-party client, whatever client asks
	// for it. The device login mints its token with the mobile web client while
	// GraphQL asks with the Android one, so comparing against a single id
	// refused a token the person had just been granted.
	if !firstPartyClients[identity.ClientID] {
		return Identity{}, fmt.Errorf("%w: client %q is not a Twitch client", ErrInvalidToken, identity.ClientID)
	}

	if identity.UserID == "" {
		return Identity{}, ErrInvalidToken
	}

	c.identity = identity

	return identity, nil
}

// gqlResponse is one element of a GraphQL response array.
type gqlResponse struct {
	Data       map[string]any `json:"data"`
	Errors     []gqlError     `json:"errors"`
	Extensions struct {
		OperationName string `json:"operationName"`
	} `json:"extensions"`
}

type gqlError struct {
	Message string `json:"message"`
	Path    []string
}

func (e *gqlError) UnmarshalJSON(raw []byte) error {
	var shape struct {
		Message string `json:"message"`
		Path    []any  `json:"path"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return err
	}

	e.Message = shape.Message
	for _, segment := range shape.Path {
		e.Path = append(e.Path, fmt.Sprint(segment))
	}

	return nil
}

// GQLError reports an operation Twitch answered with errors.
type GQLError struct {
	Operation string
	Messages  []string
}

func (e *GQLError) Error() string {
	return fmt.Sprintf("gql %s: %s", e.Operation, strings.Join(e.Messages, "; "))
}

// GQL sends one or more operations in a single request and returns their data.
// One failing operation fails the whole request; use GQLPartial when a batch
// may contain an operation Twitch refuses.
func (c *Client) GQL(ctx context.Context, ops ...gqlOperation) ([]map[string]any, error) {
	responses, err := c.sendBatch(ctx, ops)
	if err != nil {
		return nil, err
	}

	data := make([]map[string]any, 0, len(responses))
	for i, response := range responses {
		if len(response.Errors) > 0 {
			return nil, &GQLError{
				Operation: operationName(response, ops, i),
				Messages:  errorMessages(response.Errors),
			}
		}

		data = append(data, response.Data)
	}

	return data, nil
}

// GQLPartial sends a batch and keeps the operations that succeeded, reporting
// the failed ones instead of dropping the whole response.
func (c *Client) GQLPartial(ctx context.Context, ops ...gqlOperation) ([]map[string]any, []*GQLError, error) {
	responses, err := c.sendBatch(ctx, ops)
	if err != nil {
		return nil, nil, err
	}

	data := make([]map[string]any, 0, len(responses))
	var failures []*GQLError

	for i, response := range responses {
		if len(response.Errors) > 0 {
			failures = append(failures, &GQLError{
				Operation: operationName(response, ops, i),
				Messages:  errorMessages(response.Errors),
			})

			continue
		}

		data = append(data, response.Data)
	}

	return data, failures, nil
}

// sendBatch posts the operations and decodes the response array.
func (c *Client) sendBatch(ctx context.Context, ops []gqlOperation) ([]gqlResponse, error) {
	if len(ops) == 0 {
		return nil, nil
	}

	payload, err := json.Marshal(ops)
	if err != nil {
		return nil, fmt.Errorf("encode gql request: %w", err)
	}

	body, err := c.post(ctx, payload)
	if err != nil {
		return nil, err
	}

	var responses []gqlResponse
	if err := json.Unmarshal(body, &responses); err != nil {
		return nil, fmt.Errorf("decode gql response: %w", err)
	}

	resolveServerErrors(responses)

	return responses, nil
}

// operationName reads the operation name Twitch echoes back, falling back to
// the request.
func operationName(response gqlResponse, ops []gqlOperation, index int) string {
	if response.Extensions.OperationName != "" {
		return response.Extensions.OperationName
	}

	if index < len(ops) {
		name, _ := ops[index]["operationName"].(string)

		return name
	}

	return ""
}

// errorMessages flattens the messages of a failed operation.
func errorMessages(errs []gqlError) []string {
	messages := make([]string, 0, len(errs))
	for _, gqlErr := range errs {
		messages = append(messages, gqlErr.Message)
	}

	return messages
}

// GQLOne runs a single operation and returns its data object.
func (c *Client) GQLOne(ctx context.Context, op gqlOperation) (map[string]any, error) {
	data, err := c.GQL(ctx, op)
	if err != nil {
		return nil, err
	}

	if len(data) == 0 {
		return nil, errors.New("gql: empty response")
	}

	return data[0], nil
}

// post sends a GraphQL request body and returns the response bytes, retrying
// while Twitch rate-limits or fails transiently.
func (c *Client) post(ctx context.Context, payload []byte) ([]byte, error) {
	var lastErr error
	retried := false

	for attempt := range 4 {
		if err := c.limiter.Wait(ctx); err != nil {
			return nil, err
		}

		body, status, err := c.doPost(ctx, payload)
		switch {
		case err != nil:
			lastErr = err
		case status == http.StatusUnauthorized:
			// Retrying a rejected token only wastes the rate limit.
			return nil, ErrUnauthorized
		case status == http.StatusOK:
			switch {
			case retryable(body) && !retried:
				// Twitch reports these once in a while and answers cleanly on a
				// retry, which is cheaper than failing the whole refresh.
				retried = true

				if err := c.sleep(ctx, 5*time.Second); err != nil {
					return nil, err
				}

				continue
			case transient(body):
				// Twitch's backend stumbled. The loop sleeps below and tries
				// again; a longer outage is the engine's step backoff.
				lastErr = fmt.Errorf("gql: %s", firstTransient(body))
			default:
				return body, nil
			}
		case status == http.StatusTooManyRequests || status >= 500:
			lastErr = fmt.Errorf("gql: unexpected status %d", status)
		default:
			return nil, fmt.Errorf("gql: unexpected status %d: %s", status, truncate(body, 200))
		}

		if err := c.sleep(ctx, time.Duration(attempt+1)*2*time.Second); err != nil {
			return nil, err
		}
	}

	return nil, lastErr
}

// sleep waits for delay, or returns the context error.
func (c *Client) sleep(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// retryable reports whether Twitch answered an HTTP 200 whose payload carries a
// transient error worth one retry.
func retryable(body []byte) bool {
	var responses []gqlResponse
	if err := json.Unmarshal(body, &responses); err != nil {
		return false
	}

	for _, response := range responses {
		for _, err := range response.Errors {
			if err.Message == "service error" || err.Message == "PersistedQueryNotFound" {
				return true
			}
		}
	}

	return false
}

// transientGQLErrors are the errors Twitch answers with while its backend
// stumbles. Upstream retries them with backoff instead of failing the request.
var transientGQLErrors = map[string]bool{
	"service timeout":           true,
	"request cancelled":         true,
	"service unavailable":       true,
	"context deadline exceeded": true,
}

// transient reports whether the payload carries a GQL error worth another
// attempt on the request loop.
func transient(body []byte) bool {
	return firstTransient(body) != ""
}

// firstTransient returns the first retryable GQL error message in the payload.
func firstTransient(body []byte) string {
	var responses []gqlResponse
	if err := json.Unmarshal(body, &responses); err != nil {
		return ""
	}

	for _, response := range responses {
		for _, err := range response.Errors {
			if transientGQLErrors[err.Message] {
				return err.Message
			}
		}
	}

	return ""
}

// resolveServerErrors clears "server error" entries, which Twitch answers with
// the surrounding fields intact: the value at the error path becomes nil and
// the operation keeps working with the partial data.
func resolveServerErrors(responses []gqlResponse) {
	for index, response := range responses {
		if len(response.Errors) == 0 {
			continue
		}

		partial := true
		for _, gqlErr := range response.Errors {
			if gqlErr.Message != "server error" {
				partial = false

				break
			}
		}

		if !partial {
			continue
		}

		for _, gqlErr := range response.Errors {
			nullifyPath(response.Data, gqlErr.Path)
		}

		response.Errors = nil
		responses[index] = response
	}
}

// nullifyPath sets the value at an error path to nil, so a partial answer
// keeps the fields around it.
func nullifyPath(data map[string]any, path []string) {
	if data == nil || len(path) == 0 {
		return
	}

	node := data
	for _, key := range path[:len(path)-1] {
		next, ok := node[key].(map[string]any)
		if !ok {
			return
		}

		node = next
	}

	node[path[len(path)-1]] = nil
}

func (c *Client) doPost(ctx context.Context, payload []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.gqlURL, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}

	c.setCommonHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "OAuth "+c.token)

	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("gql request: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, 0, fmt.Errorf("read gql response: %w", err)
	}

	return body, res.StatusCode, nil
}

// do performs a plain request for non-GraphQL endpoints and returns the body
// and status code.
func (c *Client) do(ctx context.Context, method, url string, header map[string]string) ([]byte, int, error) {
	// Playlist traffic has its own budget, so heartbeats never eat the
	// GraphQL allowance (Twitch counts both on a sliding window).
	if err := c.mediaLimiter.Wait(ctx); err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, 0, err
	}

	c.setCommonHeaders(req)
	for key, value := range header {
		req.Header.Set(key, value)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("%s %s: %w", method, url, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, 0, fmt.Errorf("read %s: %w", url, err)
	}

	return body, res.StatusCode, nil
}

func truncate(raw []byte, limit int) string {
	s := string(raw)
	if len(s) <= limit {
		return s
	}

	return s[:limit] + "..."
}
