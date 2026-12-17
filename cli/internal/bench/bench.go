// bench marking the models provided with input and output struct with server client connection
// setup for concurrent running
// we return the latency p50, p95, p99, rps, requests, errors
package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"sync"
	"time"
)

type Config struct {
	URL         string
	StatsURL    string
	MODELS      string
	BATCHSIZE   int
	CONCURRENCY int
	DURATION    time.Duration
}

type Result struct {
	MODEL         string  `json:"model"`
	BATCHSIZE     int     `json:"barchsize"`
	REQUESTs      int     `json:"requests"`
	ERRORS        int     `json:"errors"`
	RPS           float64 `json:"rps"`
	P50MS         float64 `json:"p50_ms"`
	P95MS         float64 `json:"p95_ms"`
	P99MS         float64 `json:"p99_ms"`
	ComputeP50MS  float64 `json:"compute_p50_ms"`
	OverheadP50MS float64 `json:"overhead_p50_ms"`
	CpuPercent    float64 `json:"cpu_percent"`
	PeakMemMB     float64 `json:"peak_mem_mb"`
}

type workerStats struct {
	latency  []time.Duration
	compute  []time.Duration
	overhead []time.Duration
	errors   int
}

func Run(ctx context.Context, cfg Config) (Result, error) {
	inputs := make([]string, cfg.BATCHSIZE) // create the prefilled size in
	for i := range inputs {
		inputs[i] = "this is a eample sample input."
	}
	body, err := json.Marshal(map[string]any{"model": cfg.MODELS, "inputs": inputs})
	if err != nil {
		return Result{}, err
	}
	// check for the concurent timelimit and connection to the server
	// wait till the server responds (before or after the timelimit) or terminate if not
	ctx, cancle := context.WithTimeout(ctx, cfg.DURATION)
	defer cancle()

	client := &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{MaxIdleConnsPerHost: cfg.CONCURRENCY},
	}
	stats := make([]workerStats, cfg.CONCURRENCY)
	// get the cpu metrics compute cost and peak time
	var ss statsSummary
	var pollWG sync.WaitGroup
	if cfg.StatsURL != "" {
		pollWG.Add(1)
		go func() {
			defer pollWG.Done()
			ss = pollStats(ctx, cfg.StatsURL, 500*time.Millisecond)
		}()
	}
	pollWG.Wait()

	// without initializing the mutex lock we will update the slice
	// and keep the request sending in a loop till the timelimit is not ended or been canceled
	var wg sync.WaitGroup
	start := time.Now()

	for i := range stats {
		wg.Add(1)
		go func(s *workerStats) {
			defer wg.Done()
			for ctx.Err() == nil {
				d, c, err := oneRequest(ctx, client, cfg.URL, body)
				if err != nil {
					if ctx.Err() == nil {
						s.errors++
					}
					continue
				}
				s.latency = append(s.latency, d)
				if c > 0 {
					s.compute = append(s.compute, c)
					s.overhead = append(s.overhead, d-c)
				}
			}
		}(&stats[i])
	}
	wg.Wait()
	elapsed := time.Since(start)

	var all []time.Duration
	var allCompute []time.Duration
	var allOverhead []time.Duration

	errs := 0
	for _, s := range stats {
		all = append(all, s.latency...)
		errs += s.errors
	}

	for _, s := range stats {
		allCompute = append(allCompute, s.compute...)
		errs += s.errors
	}

	for _, s := range stats {
		allOverhead = append(allOverhead, s.overhead...)
		errs += s.errors
	}

	if len(all) == 0 {
		return Result{}, fmt.Errorf("No successful outcome{ %d errors} from the site up at : %s", errs, cfg.URL)
	}

	sort.Slice(all, func(i, j int) bool { // if you know python then it's similar to lambda fucniton for go
		return all[i] < all[j]
	})

	sort.Slice(allCompute, func(i, j int) bool {
		return allCompute[i] < allCompute[j]
	})

	sort.Slice(allOverhead, func(i, j int) bool {
		return allOverhead[i] < allOverhead[j]
	})

	return Result{
		MODEL:         cfg.MODELS,
		BATCHSIZE:     cfg.BATCHSIZE,
		REQUESTs:      len(all),
		ERRORS:        errs,
		RPS:           float64(len(all)) / elapsed.Seconds(),
		P50MS:         ms(Percentile(all, 50)),
		P95MS:         ms(Percentile(all, 95)),
		P99MS:         ms(Percentile(all, 99)),
		ComputeP50MS:  ms(Percentile(allCompute, 50)),
		OverheadP50MS: ms(Percentile(allOverhead, 50)),
		CpuPercent:    ss.MeanCPU,
		PeakMemMB:     ss.PeakMemMB,
	}, nil
}

// take the request and calculate how much time does it has took to respond (check for no response case)
// now we got 2 thing to return, latency and the computing power
func oneRequest(ctx context.Context, c *http.Client, url string, body []byte) (time.Duration, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))

	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()

	resp, err := c.Do(req)
	if err != nil {
		return 0, 0, err
	}

	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body) // always need this to maintain the connection by draining to reuse
	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("status response: %d", resp.StatusCode)
	}

	e2e := time.Since(start)

	var compute time.Duration
	if h := resp.Header.Get("X-Interface-Time-Ms"); h != "" {
		if v, perr := strconv.ParseFloat(h, 64); perr == nil {
			compute = time.Duration(v * float64(time.Millisecond))
		}
	}
	return e2e, compute, nil
}

func Percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}

	idx := int(math.Ceil(p/100*float64(len(sorted)))) - 1

	if idx < 0 {
		return 0
	}

	return sorted[idx]
}

func ms(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}
