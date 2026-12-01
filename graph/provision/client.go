package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client calls a SCIM endpoint. It is the only thing in dollycli that sends a request to an address that a tool gave, so it is strict: http or https only, only the
// host of the base address (a redirect to another host is refused), a timeout, and a limit on what it reads.
type Client struct {
	base  *url.URL
	token string
	hc    *http.Client
}

const maxResponse = 1 << 20

// NewClient makes a client for the base address (the secret BaseAddress) and the token (SecretToken, which may be empty).
func NewClient(base, token string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(base))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("the BaseAddress %q is not an http or https address", base)
	}
	c := &Client{base: u, token: token}
	c.hc = &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != u.Scheme { // the token must not go over http because an https endpoint said so
				return fmt.Errorf("the SCIM endpoint redirected from %s to %s, and dollycli does not follow a change of scheme", u.Scheme, req.URL.Scheme)
			}
			if req.URL.Host != u.Host {
				return fmt.Errorf("the SCIM endpoint redirected to another host (%s), and dollycli does not follow it", req.URL.Host)
			}
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
	return c, nil
}

// Result is the answer of the endpoint.
type Result struct {
	Status int
	Body   []byte
	Millis float64
}

// Do sends one request. path starts with a slash and is added to the base address, query included. body is written as JSON, or nil for none.
func (c *Client) Do(ctx context.Context, method, path string, body any) (Result, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return Result{}, err
		}
		rd = bytes.NewReader(b)
	}
	target := strings.TrimRight(c.base.String(), "/") + path
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Accept", "application/scim+json")
	req.Header.Set("User-Agent", "dollycli-provisioning")
	if body != nil {
		req.Header.Set("Content-Type", "application/scim+json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	start := time.Now()
	resp, err := c.hc.Do(req)
	if err != nil {
		// do not repeat the address of a tool in a way that may have a token in it: the error of net/http has the URL, and the URL has no token
		return Result{Millis: ms(start)}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil { // a cut answer (a reset, a timeout) is not an answer: a created object could be there without its id
		return Result{Status: resp.StatusCode, Millis: ms(start)}, fmt.Errorf("the answer of the SCIM endpoint was cut: %w", err)
	}
	return Result{Status: resp.StatusCode, Body: data, Millis: ms(start)}, nil
}

func ms(start time.Time) float64 { return float64(time.Since(start).Microseconds()) / 1000 }

// idOf reads the id of a SCIM object from an answer.
func idOf(body []byte) string {
	var o struct {
		ID any `json:"id"`
	}
	if json.Unmarshal(body, &o) != nil {
		return ""
	}
	return text(o.ID)
}

// firstID reads the id of the first resource of a SCIM list answer.
func firstID(body []byte) string {
	var l struct {
		Resources []struct {
			ID any `json:"id"`
		} `json:"Resources"`
	}
	if json.Unmarshal(body, &l) != nil || len(l.Resources) == 0 {
		return ""
	}
	return text(l.Resources[0].ID)
}

// Validate checks the credentials: it asks the endpoint for one user, as a test of the connection. A 2xx answer is a good one.
func (c *Client) Validate(ctx context.Context) error {
	res, err := c.Do(ctx, http.MethodGet, "/Users?count=1", nil)
	switch {
	case err != nil:
		return fmt.Errorf("could not connect to the SCIM endpoint: %w", err)
	case res.Status == http.StatusUnauthorized || res.Status == http.StatusForbidden:
		return fmt.Errorf("the SCIM endpoint refused the credentials (%d)", res.Status)
	case res.Status < 200 || res.Status > 299:
		return fmt.Errorf("the SCIM endpoint answered %d", res.Status)
	}
	return nil
}
