package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"magnet-player/server/internal/magnet"
)

const trackerList = "https://raw.githubusercontent.com/ngosang/trackerslist/master/trackers_best.txt"

func (e *Anacrolix) startRefresh() {
	ctx, cancel := context.WithCancel(context.Background())
	e.stopRefresh = cancel
	e.refreshWG.Go(func() {
		retry := time.NewTimer(0)
		defer retry.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-retry.C:
				entries, err := fetchTrackers(ctx)
				if ctx.Err() != nil {
					return
				}
				if err != nil {
					slog.Warn("tracker_refresh_failed", "err", err)
					retry.Reset(30 * time.Minute)
					continue
				}
				e.updateTrackers(entries)
				retry.Reset(12 * time.Hour)
			}
		}
	})
}

func fetchTrackers(ctx context.Context) ([]string, error) {
	client := http.Client{Timeout: 12 * time.Second,
		Transport:     &http.Transport{DialContext: magnet.PublicDial, DisableKeepAlives: true},
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, trackerList, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tracker list HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
	if err != nil {
		return nil, err
	}
	if len(data) > 65536 {
		return nil, errors.New("tracker list too large")
	}
	entries := parseTrackers(string(data))
	if len(entries) < 3 {
		return nil, errors.New("insufficient valid public trackers")
	}
	return entries, nil
}

func parseTrackers(data string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		tr := strings.TrimSpace(line)
		if len(tr) > 256 || seen[tr] || magnet.ValidateTracker(tr) != nil {
			continue
		}
		u, err := url.Parse(tr)
		if err != nil || u.Scheme == "wss" || u.Path != "/announce" || u.RawQuery != "" || u.Fragment != "" {
			continue
		}
		if u.Scheme == "udp" && u.Port() == "" {
			continue
		}
		seen[tr] = true
		out = append(out, tr)
		if len(out) == 16 {
			break
		}
	}
	return out
}

func trackerTiers(groups ...[]string) [][]string {
	seen := map[string]bool{}
	var tiers [][]string
	for _, group := range groups {
		for _, tr := range group {
			if !seen[tr] && magnet.ValidateTracker(tr) == nil {
				tiers = append(tiers, []string{tr})
				seen[tr] = true
			}
		}
	}
	return tiers
}

func (e *Anacrolix) updateTrackers(entries []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.fresh = entries
	for _, h := range e.handles {
		h.addFresh(entries)
	}
	slog.Info("tracker_refresh_ready", "entries", len(entries), "combined", len(trackerTiers(e.trackers, entries)))
}

// Bound additions over a long-lived task without restarting existing announces.
func (h *handle) addFresh(entries []string) {
	var added []string
	for _, tr := range entries {
		if h.seen[tr] || h.added >= 24 {
			continue
		}
		h.seen[tr] = true
		h.added++
		added = append(added, tr)
	}
	if len(added) > 0 {
		h.t.AddTrackers(trackerTiers(added))
	}
}

// AddTrackers extends discovery on a repeated paste without dropping buffered pieces.
func (h *handle) AddTrackers(entries []string) {
	h.owner.mu.Lock()
	defer h.owner.mu.Unlock()
	if h.owner.handles[h.id] != h {
		return
	}
	h.t.AddTrackers(trackerTiers(entries))
}
