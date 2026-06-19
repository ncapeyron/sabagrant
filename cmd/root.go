package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	cfgPath   string
	credsPath string
	verbose   bool
)

var rootCmd = &cobra.Command{
	Use:               "sabagrant",
	Short:             "Vagrant-like utility for Proxmox",
	Long:              "sabagrant manages VMs on a Proxmox cluster (clone from template, start, destroy, status) using a YAML declarative config.",
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// SetVersion wires build-time metadata (injected via -ldflags) into the root
// command so that `sabagrant --version` reports them.
func SetVersion(version, commit, date string) {
	rootCmd.Version = fmt.Sprintf("%s (commit %s, built %s)", version, commit, date)
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgPath, "config", "sabagrant.yml", "path to VMs config YAML; if unset, searches ./sabagrant.{yml,yaml} then ~/.sabagrant.{yml,yaml}")
	rootCmd.PersistentFlags().StringVar(&credsPath, "credentials", "~/.sabagrant_creds.yml", "path to Proxmox credentials YAML; if unset, searches ~/.sabagrant_creds.{yml,yaml}")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
}
