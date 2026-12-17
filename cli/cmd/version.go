package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

// command to show the version of 'MCTL'
var versioncmd = &cobra.Command{
	Use:   "version",
	Short: "Print the MCTL version",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("MCTL V0.1.2")
	},
}

func init() {
	rootCmd.AddCommand(versioncmd)
}
