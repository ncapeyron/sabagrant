package cmd

import (
	"github.com/spf13/cobra"

	"sabagrant/internal/config"
	"sabagrant/internal/proxmox"
)

// loadAll resolves both default-discovery paths and loads the config files.
// Use cmd.Flags().Changed(...) to distinguish "user passed an explicit path"
// (strict, with .yml ↔ .yaml fallback) from "use the default" (full
// discovery across cwd and $HOME).
func loadAll(cmd *cobra.Command) (*config.Config, *proxmox.Client, error) {
	cfgResolved, err := config.ResolveConfigPath(cfgPath, !cmd.Flags().Changed("config"))
	if err != nil {
		return nil, nil, err
	}
	cfg, err := config.Load(cfgResolved)
	if err != nil {
		return nil, nil, err
	}

	credsResolved, err := config.ResolveCredentialsPath(credsPath, !cmd.Flags().Changed("credentials"))
	if err != nil {
		return nil, nil, err
	}
	creds, err := config.LoadCredentials(credsResolved)
	if err != nil {
		return nil, nil, err
	}

	client := proxmox.NewClient(creds.URL, creds.TokenID, creds.Secret, creds.Insecure)
	return cfg, client, nil
}
