package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"sabagrant/internal/config"
	"sabagrant/internal/proxmox"
)

var upCmd = &cobra.Command{
	Use:   "up [name]",
	Short: "Create and start one or all VMs",
	Long:  "If [name] is omitted, applies to all VMs declared in the config. Idempotent: clones if absent, starts if stopped, no-op if running.",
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
			if err := proxmox.Up(client, name, vm); err != nil {
				return fmt.Errorf("up %s: %w", name, err)
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(upCmd)
}

func selectVMs(cfg *config.Config, args []string) map[string]config.VM {
	if len(args) == 0 {
		return cfg.VMs
	}
	out := map[string]config.VM{}
	if vm, ok := cfg.VMs[args[0]]; ok {
		out[args[0]] = vm
	}
	return out
}
