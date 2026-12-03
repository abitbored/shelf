package providers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

const maxPayload = 1 << 20

// request only receives URLs constructed from fixed trusted origins and
// validated identifiers. Redirects are rejected by the client's policy.
func (r *Registry) request(ctx context.Context, method, endpoint, body string, headers map[string]string, provider string, dest any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(body))
	if err != nil {
		return 0, ErrUnavailable
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := r.client.Do(req)
	if err != nil {
		return 0, ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		slog.Warn("provider_response", "provider", provider, "status", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusTooManyRequests && provider != "" {
		r.backoff(ctx, provider, resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPayload+1))
	if err != nil || len(data) > maxPayload || json.Unmarshal(data, dest) != nil {
		return resp.StatusCode, ErrUnavailable
	}
	return resp.StatusCode, nil
}
