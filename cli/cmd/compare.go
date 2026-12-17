// compare commmand to compare two model (now its only a single model comparision)
// Here only the command line functions will be handled, like the flags and the output format.
// compare 2 or models and compute the latencies (p50, p95, p99) and the compute latency/cost for
// for the comparision and all the functions are in the ../internal/ directory.

package cmd

import (
	"fmt"
	"time"

	"cli/internal/bench"
	"cli/internal/compare"
	"cli/internal/output"
	"cli/internal/store"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// maping the paramters to be used in compare command
var (
	url         string
	batchSize   []int
	duration    time.Duration
	warmup      time.Duration
	repeats     int
	concurrency int
	// device and metrics will not be in used as for now, but will be in use in future
	device  string
	metrics []string
)

// type result struct {
// 	Model string  `json:"model"`
// 	P95   float32 `json:"p95"`
// 	Rps   float32 `json:"rps"`
// 	Mem   float32 `json:"mem"`
// }

// compare command
// gets the requred parameters in the RunRepeat field and then return a tabler formating output of the benchmark
var compareCmd = &cobra.Command{
	Use:   "compare <modelA> <modelB> ...<and more>",
	Short: "Benchmark and compare models on compute time",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		// check for the batchsize
		for _, bs := range batchSize {
			if bs < 1 {
				return fmt.Errorf("Invlaid batch-size. batch-size must be atleast 1 give %d", bs)
			}
		}
		if concurrency < 1 || repeats < 1 || duration <= 0 {
			return fmt.Errorf("Invalid concurrency (%d) repeats (%d)", concurrency, repeats)
		}
		if device != "cpu" && device != "gpu" {
			return fmt.Errorf("invalid --device %q: use cpu or gpu", device)
		}

		cmd.SilenceUsage = true

		progress := cmd.ErrOrStderr()
		n := len(args) * len(batchSize)

		perBentch := warmup + time.Duration(repeats)*duration
		fmt.Fprintf(progress, "Running %d benchmarks, estimated time %s sec\n", n, (perBentch * time.Duration(n)).Round(time.Second))

		// have to run in sequential, cause in parallel the measurements of the benchmark will not be efficiently
		// measured and the benchmark is the outer loop so that the rows of the same benchmark will end side by side
		var results []compare.Summary
		for _, bs := range batchSize {
			for _, model := range args {
				fmt.Fprintf(progress, "model %s (bench %d)...\n", model, bs)
				s, err := compare.RunRepeated(cmd.Context(), bench.Config{
					URL:         url,
					StatsURL:    "http://localhost:8000/stats",
					MODELS:      model,
					BATCHSIZE:   bs,
					CONCURRENCY: concurrency,
					DURATION:    duration,
				}, warmup, repeats)

				if err != nil {
					if cmd.Context().Err() != nil {
						return fmt.Errorf("Interrupted!")
					}
					return fmt.Errorf("model %s (batch %d)...\n Error %w", model, bs, err)
				}
				results = append(results, s)
			}
		}
		if !noSave {
			saveRun(cmd, store.RunMeta{CreatedAt: time.Now(), Kind: "compare", URL: url, Concurrency: concurrency, Duration: duration,
				Warmup: warmup, Repeats: repeats}, results)
		}

		t := output.Table{
			Headers: []string{"MODEL", "BATCH", "RPS", "P95(ms)", "P50(ms)", "P99(ms)", "P95(range)", "compute_P50(ms)", "overhead_p50(ms)", "CPU%", "MEM(MB)", "ERRS"},
		}
		col := func(name string) int {
			for i, h := range t.Headers {
				if h == name {
					return i
				}
			}
			return -1
		}

		best := compare.BestPerBatch(results)
		for _, b := range best {
			t.Highlight = append(t.Highlight,
				[2]int{b.RPS, col("RPS")},
				[2]int{b.P50, col("P50(ms)")},
				[2]int{b.P95, col("P95(ms)")},
				[2]int{b.P99, col("P99(ms)")},
			)
		}

		for _, s := range results {
			t.Rows = append(t.Rows, []string{
				s.Result.MODEL,
				fmt.Sprint(s.Result.BATCHSIZE),
				fmt.Sprintf("%.2f", s.Result.RPS),
				fmt.Sprintf("%.2f", s.Result.P95MS),
				fmt.Sprintf("%.2f", s.Result.P50MS),
				fmt.Sprintf("%.2f", s.Result.P99MS),
				fmt.Sprintf("%.2f-%.2f", s.P95Min, s.P95Max),
				fmt.Sprintf("%.2f", s.Result.ComputeP50MS),
				fmt.Sprintf("%.2f", s.Result.OverheadP50MS),
				fmt.Sprintf("%.2f", s.Result.CpuPercent),
				fmt.Sprintf("%.2f", s.Result.PeakMemMB),
				fmt.Sprint(s.Result.ERRORS),
			})
		}

		format := viper.GetString("output")
		if err := output.Printing(cmd.OutOrStdout(), format, results, t); err != nil {
			return err
		}
		// call verdict only on when the format is table not for anything else
		if format == "table" {
			for _, bs := range batchSize {
				if v := compare.Verdict(results, bs); v != "" {
					fmt.Fprintln(cmd.OutOrStdout(), v)
				}
			}
		}
		return nil
	},
}

// no need of this preset data tabulation now!
// for the result into tabler format
// the only thing it will be here for reference/example
// its a fake thing we know this, just for small reference, keep this
// var resultCmd = &cobra.Command{
// 	Use:   "result",
// 	Short: "Shows the result in the tabler format.",
// 	RunE: func(cmd *cobra.Command, args []string) error {
// 		cmd.SilenceErrors = true
// 		result := []result{
// 			{"Lama3.2b", 2345, 34.5, 123.44},
// 			{"Lama3.1.12b", 23453, 345.5, 14237.44},
// 		}
// 		t := output.Table{Headers: []string{"MODEL", "P95 (ms)", "RPS", "MEM (MB)"}}
// 		for _, v := range result {
// 			t.Rows = append(t.Rows, []string{v.Model, fmt.Sprintf("%.1f", v.P95), fmt.Sprintf("%.1f", v.Rps), fmt.Sprintf("%.3f", v.Mem)})
// 		}
// 		return output.Printing(cmd.OutOrStderr(), viper.GetString("output"), result, t)
// 	},
// }

// flags initialization in the compare command
func init() {
	rootCmd.PersistentFlags().BoolVar(&noSave, "no-save", false, "to set that not to save in database or to save")
	rootCmd.AddCommand(compareCmd)
	// rootCmd.AddCommand(resultCmd)
	f := compareCmd.Flags()
	f.StringVar(&url, "url", "http://localhost:8000/v1/predict", "inference endpoint (the model name is set in the request body)")
	f.IntSliceVar(&batchSize, "batch-size", []int{1, 8, 32, 16}, "batch sizes to test (e.g. 1, 8, 16, 32)")
	f.DurationVar(&duration, "duration", 30*time.Second, "benchmarking duration per model")
	f.IntVar(&concurrency, "concurrency", 8, "concurrency clients")
	f.StringVar(&device, "device", "cpu", "cpu | gpu")
	f.DurationVar(&warmup, "warmup", 5*time.Second, "warmup before each model is started ")
	f.StringSliceVar(&metrics, "metrics", []string{"latency", "throughput", "memory"}, "metrics to report")
	f.IntVar(&repeats, "repeats", 3, "measured runs per model and batch-size")
	cobra.CheckErr(compareCmd.MarkFlagRequired("batch-size"))
}
