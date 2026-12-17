// create the neccessary config file and setup
// Here only we handle the command line formating, output formating and the input flags.
// all the functions are in the ../internal/ directory only

package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var allowedKeys = map[string]bool{"gateway_url": true,
	"api_key": true,
	"output":  true}

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "View and change the config settings",
}

// config settings set command
var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set the config settings in the active profile",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key, value := args[0], args[1]
		if !allowedKeys[key] {
			return fmt.Errorf("unknown key %q (valid: gateway_url, api_key, output)", key)
		}
		path := configPath()

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		// make the config file permantent by creating isolated viper
		v := viper.New()
		v.SetConfigFile(path)
		// igonre the not found error, only create the file new
		_ = v.ReadInConfig()
		v.Set(key, value) // set the config settings
		return v.WriteConfigAs(path)
	},
}

// config settings get command
var configGetCmd = &cobra.Command{
	Use:   "get <key>",
	Short: "Show the value for the key provided",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !allowedKeys[args[0]] {
			return fmt.Errorf("Unknown key provided : %q ", args[0])
		}
		val := viper.GetString(args[0])
		// never show the exact secrets hide them as you wish
		if val != "" && args[0] == "api_key" {
			val = "$$$$$$" + val[max(0, len(val)-4):] // last 4 only, hide the rest
		}
		fmt.Fprintln(cmd.OutOrStdout(), val)
		return nil
	},
}

// get the config currnt path with proper cmd visual
var configPathCmd = &cobra.Command{
	Use:   "path",
	Short: "Show the current(active) config file path ",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Fprintln(cmd.OutOrStdout(), configPath())
	},
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.AddCommand(configSetCmd, configGetCmd, configPathCmd)
}
