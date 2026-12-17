// create the model list and the model name with function/task with version.
// cammand must take the name task version
// so the command must be 'models list <and so on..>'
package cmd

import (
	"cli/internal/output"

	"github.com/spf13/viper"

	"github.com/spf13/cobra"
)

type modelInfo struct {
	Name    string `json:"name"`
	Task    string `json:"task"`
	Version string `json:"version"`
}

var modelsCmd = &cobra.Command{
	Use:   "models",
	Short: "Manage the registered models",
}

// initialise the model listing with the following model Info that allowed only
var modelsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List registered models",
	RunE: func(cmd *cobra.Command, args []string) error { // must return error so we used 'RunE'
		cmd.SilenceErrors = true
		// we set some of the models for example (objously hardcoded later we will make it more compatable)
		model := []modelInfo{
			{"metamorph", "LLM", "V_0.12.3"},
			{"inlexa", "nlp", "V_1.9.23"},
		}
		// set the table formating
		t := output.Table{Headers: []string{"NAME", "TASK", "VERSION"}}
		for _, m := range model {
			t.Rows = append(t.Rows, []string{m.Name, m.Task, m.Version})
		}
		return output.Printing(cmd.OutOrStdout(), viper.GetString("output"), model, t)

	},
}

func init() {
	rootCmd.AddCommand(modelsCmd)
	modelsCmd.AddCommand(modelsListCmd)
}
