// test the compare once for every implementation
package compare

import (
	"cli/internal/bench"
	"testing"
)

func mk(model string, bs int, rps, p95 float64) Summary {
	return Summary{Result: bench.Result{MODEL: model, BATCHSIZE: bs, RPS: rps, P50MS: p95, P95MS: p95, P99MS: p95}}
}

func TestBestPerBatch(t *testing.T) {
	results := []Summary{
		mk("small", 1, 80, 15), mk("large", 1, 30, 40), // indexes 0, 1
		mk("small", 8, 35, 30), mk("large", 8, 10, 100), // indexes 2, 3
	}
	best := BestPerBatch(results)
	if best[1].P95 != 0 || best[8].P95 != 2 || best[8].RPS != 2 {
		t.Errorf("unexpected winners: %+v", best)
	}
}
