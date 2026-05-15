package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"sabagrant/internal/proxmox"
)

var statusCmd = &cobra.Command{
	Use:   "status [name]",
	Short: "Show state of declared VMs",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, client, err := loadAll(cmd)
		if err != nil {
			return err
		}

		targets := selectVMs(cfg, args)
		if len(targets) == 0 {
			return fmt.Errorf("no VM matched")
		}

		return proxmox.Status(client, targets)
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
}
