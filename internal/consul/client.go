package consul

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const DefaultWait = 5 * time.Minute

var ErrKeyMissing = errors.New("consul: key missing")

type Client struct {
	addr string
	http *http.Client
}

func New(addr string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 0}
	}
	return &Client{addr: addr, http: httpClient}
}

type kvEntry struct {
	ModifyIndex uint64 `json:"ModifyIndex"`
	Value       string `json:"Value"`
}

func (c *Client) Get(ctx context.Context, key string, waitIndex uint64, waitTime time.Duration) ([]byte, uint64, error) {
	q := url.Values{}
	if waitIndex > 0 {
		q.Set("index", strconv.FormatUint(waitIndex, 10))
		if waitTime > 0 {
			q.Set("wait", waitTime.String())
		}
	}

	endpoint := fmt.Sprintf("%s/v1/kv/%s", c.addr, key)
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	newIndex := parseIndex(resp.Header.Get("X-Consul-Index"))

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		io.Copy(io.Discard, resp.Body)
		return nil, newIndex, ErrKeyMissing
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, newIndex, fmt.Errorf("consul: unexpected status %d: %s", resp.StatusCode, string(body))
	}

	var entries []kvEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, newIndex, fmt.Errorf("consul: decode body: %w", err)
	}
	if len(entries) == 0 {
		return nil, newIndex, ErrKeyMissing
	}

	value, err := base64.StdEncoding.DecodeString(entries[0].Value)
	if err != nil {
		return nil, newIndex, fmt.Errorf("consul: decode value: %w", err)
	}
	return value, newIndex, nil
}

func parseIndex(s string) uint64 {
	if s == "" {
		return 0
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0
	}
	return v
}
