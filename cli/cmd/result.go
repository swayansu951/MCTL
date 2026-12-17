package cmd

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"cli/internal/compare"
	"cli/internal/output"
	"cli/internal/store"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	_ "github.com/spf13/viper"
)

var (
	limit    int
	showWide bool
)

// parent command
var resultCmd = &cobra.Command{
	Use:   "result",
	Short: "Browse the saved benchmark in database",
}

func openStore() (*store.Store, error) {
	return store.Open(filepath.Join(configDir(), "history.db"))
}

// list all the records of benchmark from the database
var ListComparisionCmd = &cobra.Command{
	Use:   "list",
	Short: "shows the benchmark list from the database",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {

		if limit < 2 {
			return fmt.Errorf("--limit must be set greater than 2")
		}
		cmd.SilenceErrors = true

		st, err := openStore()
		if err != nil {
			return err
		}
		defer st.Close()

		t := output.Table{
			Headers: []string{"ID", "WHEN", "KIND", "MODELS", "ROWS", "CONC", "REPEATS"},
		}

		listRuns, err := st.ListRuns(cmd.Context(), limit)
		if err != nil {
			return fmt.Errorf("failed to list benchmark runs : %w", err)
		}

		for _, d := range listRuns {
			t.Rows = append(t.Rows, []string{
				fmt.Sprintf("%d", d.ID),
				d.CreatedAt.Format("2006-01-02 15:04"),
				d.Kind,
				d.Models,
				d.Rows,
				fmt.Sprintf("%d", d.Concurrency),
				fmt.Sprintf("%d", d.Repeats),
			})
		}
		return output.Printing(cmd.OutOrStdout(), viper.GetString("output"), listRuns, t)
	},
}

// show the details of the benchmark from the database based on the ID
var ShowIdCompCmd = &cobra.Command{
	Use:   "show <id>",
	Short: "show the result stored in the database based on the ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("Invalid index value %q\n see 'mctl result list'", args[0])
		}

		cmd.SilenceErrors = true

		st, err := openStore()
		if err != nil {
			return err
		}
		defer st.Close()

		meta, results, err := st.GetRun(cmd.Context(), id)
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("No run with id %d", id)
		}
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStderr(), "run Id %d | When %s | Kind %s | concurrency %d | duration %s | warmup %s | repeats %d \n",
			meta.ID, meta.CreatedAt, meta.Kind, meta.Concurrency, meta.Duration, meta.Warmup, meta.Repeats)

		return output.Printing(cmd.OutOrStdout(), viper.GetString("output"), results, resultsTable(results, showWide))
	},
}

// save the results in a  tabler format in the database each row in a []string format
func resultsTable(results []compare.Summary, showWide bool) output.Table {
	headers := []string{"MODEL", "BATCH", "RPS", "P95(ms)", "COMPUTE(ms)", "OVERHEAD(ms)", "CPU%", "MEM(MB)"}

	if showWide {
		headers = append(headers, "P50(ms)", "P99(ms)", "P95 RANGE", "REQs", "ERRs")
	}

	t := output.Table{Headers: headers}

	for _, s := range results {
		r := s.Result
		rows := []string{
			r.MODEL,
			strconv.Itoa(r.BATCHSIZE),
			fmt.Sprintf("%.2f", r.RPS),
			fmt.Sprintf("%.2f", r.P95MS),
			fmt.Sprintf("%.2f", r.ComputeP50MS),
			fmt.Sprintf("%.2f", r.OverheadP50MS),
			fmt.Sprintf("%.2f", r.CpuPercent),
			fmt.Sprintf("%.2f", r.PeakMemMB),
		}

		if showWide {
			rng := "-" // if no need of getting the range of p50

			if s.P95Min != s.P95Max {
				rng = fmt.Sprintf("%.2f-%.2f", s.P95Min, s.P95Max)
			}
			rows = append(rows,
				fmt.Sprintf("%.2f", r.P50MS),
				fmt.Sprintf("%.2f", r.P99MS),
				rng,
				strconv.Itoa(r.REQUESTs),
				strconv.Itoa(r.ERRORS),
			)
		}
		t.Rows = append(t.Rows, rows)
	}
	// hightlight the winner model benchmarks
	for _, b := range compare.BestPerBatch(results) {
		t.Highlight = append(t.Highlight, [2]int{b.RPS, 2}, [2]int{b.P95, 3})
	}
	return t
}

func init() {
	rootCmd.AddCommand(resultCmd)
	resultCmd.AddCommand(ListComparisionCmd, ShowIdCompCmd)

	ListComparisionCmd.Flags().IntVar(&limit, "limit", 5, "To show max number of runs")
	ShowIdCompCmd.Flags().BoolVar(&showWide, "wide", false, "To show the full width of the table content")
}
