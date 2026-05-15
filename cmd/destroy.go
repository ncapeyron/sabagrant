package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"sabagrant/internal/proxmox"
)

var destroyCmd = &cobra.Command{
	Use:   "destroy [name]",
	Short: "Stop and delete one or all VMs",
	Long:  "If [name] is omitted, applies to all VMs declared in the config. Stops the VM if running, then deletes it from Proxmox.",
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

		for name, vm := range targets {
			if err := proxmox.Destroy(client, name, vm); err != nil {
				return fmt.Errorf("destroy %s: %w", name, err)
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(destroyCmd)
}
