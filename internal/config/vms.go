package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type Network struct {
	Bridge  string   `yaml:"bridge"`
	Mode    string   `yaml:"mode"`
	IP      string   `yaml:"ip,omitempty"`
	Gateway string   `yaml:"gateway,omitempty"`
	DNS     []string `yaml:"dns,omitempty"`
}

type VM struct {
	Type              string   `yaml:"type,omitempty"`
	Node              string   `yaml:"node"`
	Template          string   `yaml:"template"`
	VMID              int      `yaml:"vmid,omitempty"`
	Tags              []string `yaml:"tags,omitempty"`
	Cores             int      `yaml:"cores"`
	Memory            int      `yaml:"memory"`
	Swap              int      `yaml:"swap,omitempty"`
	DiskSize          string   `yaml:"disk_size"`
	Storage           string   `yaml:"storage"`
	Network           Network  `yaml:"network"`
	CIUser            string   `yaml:"ci_user,omitempty"`
	SSHAuthorizedKeys string   `yaml:"ssh_authorized_keys,omitempty"`
	Unprivileged      *bool    `yaml:"unprivileged,omitempty"`
	Nested            *bool    `yaml:"nested,omitempty"`
	// Provision is a shell script (multiline block) executed inside the VM
	// once, right after creation, via the qemu-guest-agent. It is fed to
	// /bin/sh -e on stdin, so any failing line aborts the script.
	Provision string `yaml:"provision,omitempty"`
}

type Config struct {
	VMs map[string]VM `yaml:"vms"`
}

func Load(path string) (*Config, error) {
	expanded, err := ExpandHome(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(expanded)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if len(c.VMs) == 0 {
		return nil, fmt.Errorf("no VMs declared in %s", path)
	}
	for name, vm := range c.VMs {
		if vm.Type == "" {
			vm.Type = "qemu"
		}
		if err := validateVM(name, vm); err != nil {
			return nil, err
		}
		c.VMs[name] = vm
	}
	return &c, nil
}

func validateVM(name string, vm VM) error {
	if vm.Type != "qemu" && vm.Type != "lxc" {
		return fmt.Errorf("vm %q: invalid type %q (must be qemu or lxc)", name, vm.Type)
	}
	if vm.Type == "lxc" {
		if vm.CIUser != "" {
			return fmt.Errorf("vm %q: ci_user is only supported for type=qemu (LXC uses the template's default user, typically root)", name)
		}
		if vm.DiskSize == "" {
			return fmt.Errorf("vm %q: disk_size is required for type=lxc (used to size the rootfs at creation)", name)
		}
		if strings.TrimSpace(vm.Provision) != "" {
			return fmt.Errorf("vm %q: provision is not supported for type=lxc (Proxmox has no LXC exec API; remove the provision block or switch to type=qemu)", name)
		}
	}
	if vm.Type == "qemu" && vm.Swap != 0 {
		return fmt.Errorf("vm %q: swap is only supported for type=lxc", name)
	}
	if vm.Type == "qemu" && vm.Unprivileged != nil {
		return fmt.Errorf("vm %q: unprivileged is only supported for type=lxc", name)
	}
	if vm.Type == "qemu" && vm.Nested != nil {
		return fmt.Errorf("vm %q: nested is only supported for type=lxc", name)
	}
	return nil
}
