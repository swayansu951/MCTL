package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"time"
)

type serverStats struct {
	RSSMB      float64 `json:"rss_mb"`
	CPUPercent float64 `json:"cpu_percent"`
}

type statsSummary struct {
	PeakMemMB float64
	MeanCPU   float64
}

// fetch the compute details the latency and the cpu cost
func fetchStats(ctx context.Context, c *http.Client, url string) (serverStats, error) {
	var st serverStats
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return st, err
	}

	resp, err := c.Do(req)
	if err != nil {
		return st, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return st, fmt.Errorf("stats status %d", resp.StatusCode)
	}
	return st, json.NewDecoder(resp.Body).Decode(&st)
}

// calculates the cpu latency P50 and the percentage of compute
func pollStats(ctx context.Context, url string, every time.Duration) statsSummary {
	// keep 2 sec of timeout
	client := http.Client{Timeout: 2 * time.Second}
	_, _ = fetchStats(ctx, &client, url)

	var statSum statsSummary
	var cpuTotal float64
	samples := 0
	tickers := time.NewTicker(every)
	defer tickers.Stop()

	// block until the context is canceled or the ticker fires
	for {
		select {
		case <-ctx.Done():
			if samples > 0 {
				statSum.MeanCPU = cpuTotal / float64(samples)
			}
			return statSum

		case <-tickers.C:
			st, err := fetchStats(ctx, &client, url)
			if err != nil {
				continue
			}
			statSum.PeakMemMB = math.Max(statSum.PeakMemMB, st.RSSMB)
			cpuTotal += st.CPUPercent
			samples++
		}
	}
}
