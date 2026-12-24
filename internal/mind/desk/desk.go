// Package desk carries what a creature types at its machine to the gatekeeper,
// and brings back what the screen shows (ADR 0031).
package desk

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"symbios/generated/go/contracts"
)

// Client speaks to the gatekeeper.
type Client struct {
	url  string
	key  string
	log  *slog.Logger
	http *http.Client
}

// New is a client for the gatekeeper at base, which is on this computer.
func New(base, key string, log *slog.Logger) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.Path != "" || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() {
		return nil, errors.New("SYMBIOS_DESK_URL must be an address of this computer, such as http://127.0.0.1:8095")
	}
	if len(key) < 24 {
		return nil, errors.New("SYMBIOS_DESK_KEY must be set, at least 24 characters, as for the gatekeeper")
	}
	return &Client{url: base + "/v1/desk", key: key, log: log, http: &http.Client{
		Timeout:       90 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport:     &http.Transport{Proxy: nil, MaxIdleConns: 1, IdleConnTimeout: time.Minute},
	}}, nil
}

// Do has one thing done. A gatekeeper that does not answer is a dark screen.
func (c *Client) Do(ctx context.Context, r contracts.DeskRequest) contracts.DeskReply {
	reply, err := c.do(ctx, r)
	if err != nil {
		c.log.Warn("mind: its machine stays dark", "err", err)
		return contracts.DeskReply{ID: r.ID, Files: []contracts.DeskFile{}, Refused: new(contracts.DeskRefusalOff)}
	}
	return reply
}

func (c *Client) do(ctx context.Context, r contracts.DeskRequest) (contracts.DeskReply, error) {
	raw, err := contracts.Marshal(r)
	if err != nil {
		return contracts.DeskReply{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(raw))
	if err != nil {
		return contracts.DeskReply{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return contracts.DeskReply{}, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if err != nil {
		return contracts.DeskReply{}, err
	}
	if res.StatusCode != http.StatusOK {
		return contracts.DeskReply{}, fmt.Errorf("the gatekeeper answered %d", res.StatusCode)
	}
	reply, err := contracts.Decode[contracts.DeskReply](out)
	if err == nil && reply.ID != r.ID {
		err = errors.New("the gatekeeper answered something else")
	}
	return reply, err
}
