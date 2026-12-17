package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"charm.land/lipgloss/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// var outputformat string
var (
	cfgfile string
	profile string
)

// the root command
var rootCmd = &cobra.Command{
	Use:   "mctl",
	Short: "Control space for ML serving platform",
	Long:  "mlctl manages models, compares their compute cost, runs benchmarks, and inspects the platform from the terminal.",
}

// to execute the command via calling this from main file
func Execute() {
	// so that the context will be there, then we can run the benchmark with 'ctrl+c' to cancel
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rootCmd.SilenceErrors = true
	if err := rootCmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render("error ")+err.Error())
		os.Exit(1)
	}
}

// output format
func init() {
	// rootCmd.PersistentFlags().StringVar(&outputformat, "output", "o", "output format: table|csv|json")
	// now we will make it where the command runs 2nd and the flags are parsed 1st
	cobra.OnInitialize(initConfig)

	pf := rootCmd.PersistentFlags()
	pf.StringVar(&cfgfile, "config", "", "config file (default: <user config dir>/mctl/config.yaml)")
	pf.StringVar(&profile, "profile", "default", "config profile to user ")
	pf.StringP("output", "o", "table", "output format: table|json|csv")

	cobra.CheckErr(viper.BindPFlag("output", pf.Lookup("output")))

}

// sets the config directory and return a string
func configDir() string {
	base, err := os.UserConfigDir()
	cobra.CheckErr(err)
	return filepath.Join(base, "MCTL")
}

// sets the config file
func configPath() string {
	if cfgfile != "" {
		return cfgfile
	}
	name := "config.yaml"

	if profile != "" {
		name = "config-" + profile + ".yaml"
	}
	return filepath.Join(configDir(), name)
}

// set the config command.
func initConfig() {
	viper.SetConfigFile(configPath())
	viper.SetDefault("gateway_url", "http://localhost:8000") // set default gateway url if not provided (localhost)
	// set the prefix for the command
	viper.SetEnvPrefix("MCTL")
	viper.AutomaticEnv() // automatic match environment variables if anyone exits

	if err := viper.ReadInConfig(); err != nil {
		// check the error, if not file error then which error
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) && !errors.Is(err, os.ErrNotExist) {
			cobra.CheckErr(err)
		}
	}
}
