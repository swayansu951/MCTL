package cmd

import (
	"cli/internal/compare"
	"cli/internal/store"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
)

var noSave bool

func saveRun(cmd *cobra.Command, meta store.RunMeta, results []compare.Summary) {
	if noSave {
		return
	}
	st, err := store.Open(filepath.Join(configDir(), "history.db"))
	if err != nil {
		fmt.Fprintln(cmd.ErrOrStderr(), "WARNING: could not open history.\n", err)
		return
	}
	defer st.Close()
	id, err := st.SaveRun(cmd.Context(), meta, results)
	if err != nil {
		fmt.Fprintln(cmd.ErrOrStderr(), "WARNING: could not save run. \n", err)
		return
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "save as run %d\n", id)
}
