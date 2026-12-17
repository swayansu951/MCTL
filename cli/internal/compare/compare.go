// compre the models by running them sequencially one after another, to avoid the in efficient
// model selection, later we added best model selection and suggest that model and its power comparision

// we get the request from the URL and then that data is computed via bench and that values are being
// summarized formatingly with getting the best per batch for more convenience.

package compare

import (
	"cli/internal/bench"
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"
)

type Summary struct {
	Result bench.Result
	P95Min float64 `json:"p95_min_ms"`
	P95Max float64 `json:"p95_max_ms"`
	Runs   int     `json:"runs"`
}

// holds the best model's matrics, later highlights it up.
type Best struct {
	RPS, P50, P95, P99 int
}

func RunRepeated(ctx context.Context, cfg bench.Config, warmup time.Duration, repeats int) (Summary, error) {
	if warmup > 0 {
		w := cfg
		w.DURATION = warmup
		// catch only the result discarded error
		if _, err := bench.Run(ctx, w); err != nil {
			return Summary{}, fmt.Errorf("Error at warmup: %w", err)
		}
	}
	runs := make([]bench.Result, 0, repeats) // create a rsult type for the length of repeats.
	for i := 0; i < repeats; i++ {
		r, err := bench.Run(ctx, cfg)
		if err != nil {
			return Summary{}, err
		}
		runs = append(runs, r)

	}
	return Summarize(runs), nil
}

// collects each metrics one after another (eg. r1.p95, r1.p99...)
func collect(runs []bench.Result, f func(bench.Result) float64) []float64 {
	xs := make([]float64, len(runs))

	for i, j := range runs {
		xs[i] = f(j) // extract the float values from the Reuslt and allocate to the xs's ith position.
	}
	return xs
}

// gives the formating of Summary using the Result from the bench
// make the summary the time it gets repeated.
func Summarize(runs []bench.Result) Summary {
	p95 := collect(runs, func(r bench.Result) float64 { return r.P95MS }) // only collect the p95 from the result
	cp50 := collect(runs, func(r bench.Result) float64 { return r.ComputeP50MS })
	op50 := collect(runs, func(r bench.Result) float64 { return r.OverheadP50MS })

	lo, hi := p95[0], p95[0]
	for _, v := range p95 {
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}

	totalReqs, totalErrors := 0, 0

	for _, r := range runs {
		totalReqs += r.REQUESTs
		totalErrors += r.ERRORS
	}

	return Summary{
		Result: bench.Result{
			MODEL:         runs[0].MODEL,
			BATCHSIZE:     runs[0].BATCHSIZE,
			REQUESTs:      totalReqs,
			ERRORS:        totalErrors,
			RPS:           Median(collect(runs, func(r bench.Result) float64 { return r.RPS })),
			P50MS:         Median(collect(runs, func(r bench.Result) float64 { return r.P50MS })),
			P95MS:         Median(p95),
			P99MS:         Median(collect(runs, func(r bench.Result) float64 { return r.P99MS })),
			ComputeP50MS:  Median(cp50),
			OverheadP50MS: Median(op50),
			CpuPercent:    runs[0].CpuPercent,
			PeakMemMB:     runs[0].PeakMemMB,
		},

		P95Min: lo,
		P95Max: hi,
		Runs:   len(runs),
	}

}

func Median(xs []float64) float64 {
	xs_copy := slices.Clone(xs)
	slices.Sort(xs_copy)

	mid := len(xs_copy) / 2
	if len(xs_copy)%2 == 0 {
		return (xs_copy[mid-1] + xs_copy[mid]) / 2
	}
	return xs_copy[mid]
}

// see the best paramters and then add them to the best map..
func BestPerBatch(results []Summary) map[int]Best {
	best := make(map[int]Best)
	for i, s := range results {
		b, seen := best[s.Result.BATCHSIZE]
		if !seen {
			best[s.Result.BATCHSIZE] = Best{i, i, i, i}
			continue
		}
		if s.Result.RPS > results[b.RPS].Result.RPS {
			b.RPS = i
		}
		if s.Result.P50MS < results[b.P50].Result.P50MS {
			b.P50 = i
		}
		if s.Result.P95MS < results[b.P95].Result.P95MS {
			b.P95 = i
		}
		if s.Result.P99MS < results[b.P99].Result.P99MS {
			b.P99 = i
		}
		best[s.Result.BATCHSIZE] = b
	}
	return best
}

// compare the faster model with the runner-up at P95 (min-max) for one batch-size
func Verdict(results []Summary, batch int) string {
	var group []Summary
	for _, s := range results {
		if s.Result.BATCHSIZE == batch {
			group = append(group, s)
		}
	}
	if len(group) < 2 {
		return ""
	}
	// get the best one by sorting it
	sort.Slice(group, func(i, j int) bool { return group[i].Result.P95MS < group[j].Result.P95MS })
	best, next := group[0], group[1]

	if best.Result.P95MS < 0 {
		return ""
	}
	// if the both models are like little equal then add them to close call that both have same results
	// may be the best model's latency is more or the worst's once latency is less.
	if next.Result.P95MS <= best.Result.P95MS {
		return fmt.Sprintf("Batch %d: %s and %s are too close to call (P95 ranges overlap)", batch, best.Result.MODEL, next.Result.MODEL)
	}
	return fmt.Sprintf("Batch %d: %s is %.1fx faster than %s (%.1f ms vs %.1f ms)", batch, best.Result.MODEL, next.Result.P95MS/best.Result.P95MS, next.Result.MODEL, best.Result.P95MS, next.Result.P95MS)
}

// may be used in the conversion for the Bench a single model to get these as output from the result to summary
func FromSingle(r bench.Result) Summary {
	return Summary{Result: r, P95Min: r.P95MS, P95Max: r.P95MS, Runs: 1}
}
