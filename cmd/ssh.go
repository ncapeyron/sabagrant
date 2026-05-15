package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"sabagrant/internal/proxmox"
)

var (
	sshIdentity string
	sshPort     int
)

var sshCmd = &cobra.Command{
	Use:   "ssh <name> [-- <remote-command>...]",
	Short: "SSH into a running VM or container managed by sabagrant",
	Long:  "Opens an interactive SSH session to a sabagrant-managed resource. Args after `--` are passed as a remote command (non-interactive). Replaces the current process with ssh.",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, client, err := loadAll(cmd)
		if err != nil {
			return err
		}

		dashIdx := cmd.ArgsLenAtDash()
		var name string
		var remote []string
		if dashIdx < 0 {
			if len(args) != 1 {
				return fmt.Errorf("expected one VM name; got %d positional args (use `--` before the remote command)", len(args))
			}
			name = args[0]
		} else {
			if dashIdx != 1 {
				return fmt.Errorf("expected exactly one VM name before `--`; got %d", dashIdx)
			}
			name = args[0]
			remote = args[1:]
		}

		vm, ok := cfg.VMs[name]
		if !ok {
			return fmt.Errorf("VM %q not declared in config", name)
		}

		return proxmox.SSH(client, name, vm, sshIdentity, sshPort, remote)
	},
}

func init() {
	sshCmd.Flags().StringVarP(&sshIdentity, "identity", "i", "", "path to SSH private key (passed to ssh -i; default: ssh-agent / ~/.ssh/id_*)")
	sshCmd.Flags().IntVarP(&sshPort, "port", "p", 0, "SSH port (default: 22)")
	rootCmd.AddCommand(sshCmd)
}
