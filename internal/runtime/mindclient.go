package runtime

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"symbios/generated/go/contracts"
)

// MindClient calls the cognition worker. Every request and response is
// validated against the contracts; the scheduler (Wave 1D) calls Decide from
// its own goroutine, never from the tick loop.
type MindClient struct {
	BaseURL string
	Token   string // shared secret; sent as a bearer token
	HTTP    *http.Client
}

// ErrMindUnavailable wraps transport failures (the world continues on reflexes).
var ErrMindUnavailable = errors.New("runtime: mind worker unavailable")

const maxMindResponse = 1 << 20

// Decide posts a DecisionRequest and returns the validated DecisionResult.
func (c *MindClient) Decide(ctx context.Context, req contracts.DecisionRequest) (contracts.DecisionResult, error) {
	var out contracts.DecisionResult
	body, err := contracts.Encode(req)
	if err != nil {
		return out, fmt.Errorf("runtime: invalid decision request: %w", err)
	}
	deadline := time.UnixMilli(int64(req.DeadlineUnixMillis))
	ctx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/v1/decisions", bytes.NewReader(body))
	if err != nil {
		return out, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Authorization", "Bearer "+c.Token)
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(hr)
	if err != nil {
		return out, fmt.Errorf("%w: %v", ErrMindUnavailable, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxMindResponse+1))
	if err != nil {
		return out, fmt.Errorf("%w: %v", ErrMindUnavailable, err)
	}
	if len(raw) > maxMindResponse {
		return out, fmt.Errorf("%w: response exceeds %d bytes", ErrMindUnavailable, maxMindResponse)
	}
	if resp.StatusCode != http.StatusOK {
		apiErr, derr := contracts.Decode[contracts.APIError](raw)
		if derr != nil {
			return out, fmt.Errorf("%w: status %d", ErrMindUnavailable, resp.StatusCode)
		}
		return out, fmt.Errorf("runtime: mind error %s: %s", apiErr.Code, apiErr.Message)
	}
	out, err = contracts.Decode[contracts.DecisionResult](raw)
	if err != nil {
		return out, fmt.Errorf("runtime: invalid decision result: %w", err)
	}
	var gotID contracts.RequestID
	switch {
	case out.DecisionProposal != nil:
		gotID = out.DecisionProposal.RequestID
	case out.DecisionFailure != nil:
		gotID = out.DecisionFailure.RequestID
	}
	if subtle.ConstantTimeCompare([]byte(gotID), []byte(req.RequestID)) != 1 {
		return out, fmt.Errorf("runtime: decision result for %s, expected %s", gotID, req.RequestID)
	}
	return out, nil
}
