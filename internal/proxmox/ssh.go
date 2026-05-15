package proxmox

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"sabagrant/internal/config"
)

func SSH(c *Client, name string, vm config.VM, identity string, port int, remoteCmd []string) error {
	resources, err := listVMs(c)
	if err != nil {
		return err
	}
	r, result := lookupVM(resources, name, vm)
	switch result {
	case LookupMissing:
		return fmt.Errorf("%s %q: not found in cluster (run `sabagrant up %s` first)", vm.Type, name, name)
	case LookupUnmanaged:
		return fmt.Errorf("%s with vmid=%d / name=%q exists but is not managed by sabagrant; refusing to ssh", vm.Type, r.VMID, r.Name)
	}

	realStatus, err := c.currentStatus(vm.Type, r.Node, r.VMID)
	if err != nil {
		return fmt.Errorf("current status: %w", err)
	}
	if realStatus != "running" {
		return fmt.Errorf("[%s] not running (status=%s); start with `sabagrant up %s`", name, realStatus, name)
	}

	ip := c.fetchIPs(vm.Type, r.Node, r.VMID)
	if ip == "-" {
		return fmt.Errorf("[%s] running but no IP available (qemu-guest-agent installed and started?)", name)
	}
	if i := strings.Index(ip, ","); i >= 0 {
		ip = ip[:i]
	}

	user := sshUser(vm)

	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		return fmt.Errorf("ssh binary not found in PATH: %w", err)
	}

	args := []string{"ssh",
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "LogLevel=ERROR",
	}
	if identity != "" {
		args = append(args, "-i", identity)
	}
	if port != 0 {
		args = append(args, "-p", strconv.Itoa(port))
	}
	args = append(args, fmt.Sprintf("%s@%s", user, ip))
	args = append(args, remoteCmd...)

	fmt.Fprintf(os.Stderr, "[%s] ssh %s@%s\n", name, user, ip)
	return syscall.Exec(sshPath, args, os.Environ())
}

func sshUser(vm config.VM) string {
	if vm.CIUser != "" {
		return vm.CIUser
	}
	return "root"
}
