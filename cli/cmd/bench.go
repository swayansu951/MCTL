// takes the 'url', 'batch-size', 'concurrency' and 'duration'
// command for running benchmarking models
// bench mark single model, with its compute and overhead
// it's the command line show up, all the flags and the format of result (json, table, csv) will be only
// controled over here while calling the functions from the ../internal/ directory only.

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

var (
	Model       string
	Url         string
	Batchsize   int
	Duration    time.Duration
	Concurrency int
)

var benchCmd = &cobra.Command{
	Use:   "bench",
	Short: "Run and inspect model benchmarks",
}

// damn! takes the input like the above vars and then returns in table format with the values that we got from the benchmark result
var benchrunCmd = &cobra.Command{
	Use:   "run <model>",
	Short: "benchmark the models using the url (by default its to local '../v1/predict')",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error { // see the config inputs like model, url, batch size, duration, concurrency
		cmd.SilenceErrors = true

		cfg := bench.Config{
			URL:         Url,
			StatsURL:    "http://localhost:8000/stats",
			MODELS:      args[0],
			BATCHSIZE:   Batchsize,
			CONCURRENCY: Concurrency,
			DURATION:    Duration,
		}

		resp, err := bench.Run(cmd.Context(), cfg)
		if err != nil {
			return fmt.Errorf("benchmark failed: %w", err)
		}

		if !noSave {
			saveRun(cmd, store.RunMeta{CreatedAt: time.Now(), Kind: "bench", URL: url, Concurrency: concurrency,
				Duration: duration, Repeats: 1}, []compare.Summary{compare.FromSingle(resp)})
		}

		t := output.Table{Headers: []string{"MODEL", "BATCH", "REQS", "ERRS", "RPS", "P50(MS)", "P95(MS)", "P99(MS)", "ComputeP50(MS)", "OverheadP50(MS)", "CPU%", "MEM(MB)"},
			Rows: [][]string{
				{
					resp.MODEL,
					fmt.Sprintf("%d", resp.BATCHSIZE),
					fmt.Sprintf("%d", resp.REQUESTs),
					fmt.Sprintf("%d", resp.ERRORS),
					fmt.Sprintf("%.3f", resp.RPS),
					fmt.Sprintf("%.3f", resp.P50MS),
					fmt.Sprintf("%.3f", resp.P95MS),
					fmt.Sprintf("%.3f", resp.P99MS),
					fmt.Sprintf("%.2f", resp.ComputeP50MS),
					fmt.Sprintf("%.2f", resp.OverheadP50MS),
					fmt.Sprintf("%.2f", resp.CpuPercent),
					fmt.Sprintf("%.2f", resp.PeakMemMB),
				},
			},
		}
		return output.Printing(cmd.OutOrStdout(), viper.GetString("output"), resp, t)
	},
}

func init() {

	rootCmd.AddCommand(benchCmd)
	benchCmd.AddCommand(benchrunCmd)

	f := benchrunCmd.Flags()
	f.StringVar(&Model, "model", "", "model name")
	f.StringVar(&Url, "url", "http://localhost:8000/v1/predict", "url for the site you want to redirect(default its localhost)")
	f.IntVar(&Batchsize, "batch-size", 0, "number of batches")
	f.DurationVar(&Duration, "duration", 30*time.Second, "benchmark size took per model")
	f.IntVar(&Concurrency, "concurrency", 0, "concurrency clients")
	cobra.CheckErr(benchrunCmd.MarkFlagRequired("batch-size"))
	cobra.CheckErr(benchrunCmd.MarkFlagRequired("concurrency"))
	cobra.CheckErr(benchrunCmd.MarkFlagRequired("duration"))
}
