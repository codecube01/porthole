// Package subs refreshes subscription sources.
package subs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/codecube01/porthole/internal/links"
	"github.com/codecube01/porthole/internal/state"
)

// Fetcher downloads a subscription body.
type Fetcher func(ctx context.Context, url string) ([]byte, error)

const (
	defaultRefreshHours = 12
	maxBody             = 5 << 20
)

// FetchError is a fetch failure whose message is safe to show (no URL).
type FetchError struct{ Msg string }

func (e *FetchError) Error() string { return e.Msg }

// HTTPFetcher is the production Fetcher. Its errors never contain the URL.
func HTTPFetcher(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, &FetchError{"invalid subscription URL"}
	}
	req.Header.Set("User-Agent", "github.com/codecube01/porthole/0.1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, &FetchError{"timeout"}
		}
		return nil, &FetchError{"request failed"}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &FetchError{fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, &FetchError{"read failed"}
	}
	return b, nil
}

// Refresh re-fetches a subscription source. On any failure the old Nodes and
// UpdatedAt are kept and LastError is set (without the URL).
func Refresh(ctx context.Context, src *state.Source, fetch Fetcher, now time.Time) {
	if src.Kind != "subscription" {
		return
	}
	body, err := fetch(ctx, src.Raw)
	if err != nil {
		// err may embed the URL (e.g. *url.Error), so only a generic message is kept.
		src.LastError = "fetch failed"
		if ctx.Err() != nil {
			src.LastError = "fetch failed: cancelled or timed out"
		} else if fe := (*FetchError)(nil); errors.As(err, &fe) {
			src.LastError = "fetch failed: " + fe.Msg
		}
		return
	}
	uris, err := links.DecodeSubscription(body)
	if err != nil {
		src.LastError = "subscription has no valid links"
		return
	}
	var nodes []links.Node
	skipped := 0
	for _, u := range uris {
		n, err := links.ParseLink(u)
		if err != nil {
			skipped++
			continue
		}
		nodes = append(nodes, n)
	}
	if len(nodes) == 0 {
		src.LastError = "subscription has no valid links"
		return
	}
	src.Nodes = nodes
	src.UpdatedAt = now
	src.LastError = ""
	switch {
	case skipped == 1:
		src.LastError = "1 link skipped"
	case skipped > 1:
		src.LastError = fmt.Sprintf("%d links skipped", skipped)
	}
}

// Due reports whether a subscription source should be refreshed now.
func Due(src state.Source, now time.Time) bool {
	if src.Kind != "subscription" {
		return false
	}
	h := src.RefreshHours
	if h <= 0 {
		h = defaultRefreshHours
	}
	return !src.UpdatedAt.Add(time.Duration(h) * time.Hour).After(now)
}
