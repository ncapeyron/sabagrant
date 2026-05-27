package proxmox

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"sabagrant/internal/config"
)

const (
	agentWaitTimeout = 90 * time.Second
	agentExecTimeout = 30 * time.Minute
)

// waitAgent blocks until the qemu-guest-agent responds to ping or the
// timeout elapses. agent=1 in the VM config is not enough — the package
// must also be installed and running inside the guest.
func (c *Client) waitAgent(node string, vmid int) error {
	deadline := time.Now().Add(agentWaitTimeout)
	path := fmt.Sprintf("/nodes/%s/qemu/%d/agent/ping", node, vmid)
	for {
		if err := c.do("POST", path, url.Values{}, nil); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("qemu-guest-agent on vmid=%d not responding after %s (is the qemu-guest-agent package installed and running in the guest?)", vmid, agentWaitTimeout)
		}
		time.Sleep(2 * time.Second)
	}
}

type execResult struct {
	Exited   int    `json:"exited"`
	ExitCode int    `json:"exitcode"`
	OutData  string `json:"out-data"`
	ErrData  string `json:"err-data"`
}

// agentExec runs cmd inside the guest via qemu-guest-agent. If stdin is
// non-empty, it is fed to the command's stdin via the agent's input-data
// parameter. The call blocks until the command exits (or agentExecTimeout).
func (c *Client) agentExec(node string, vmid int, cmd []string, stdin string) (*execResult, error) {
	body := url.Values{}
	for _, arg := range cmd {
		body.Add("command", arg)
	}
	if stdin != "" {
		body.Set("input-data", stdin)
	}
	var launch struct {
		PID int `json:"pid"`
	}
	if err := c.do("POST", fmt.Sprintf("/nodes/%s/qemu/%d/agent/exec", node, vmid), body, &launch); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(agentExecTimeout)
	statusPath := fmt.Sprintf("/nodes/%s/qemu/%d/agent/exec-status?pid=%d", node, vmid, launch.PID)
	for {
		var res execResult
		if err := c.do("GET", statusPath, nil, &res); err != nil {
			return nil, err
		}
		if res.Exited == 1 {
			return &res, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("agent exec timed out (pid=%d) after %s", launch.PID, agentExecTimeout)
		}
		time.Sleep(time.Second)
	}
}

// provision runs the YAML-declared provision script inside a freshly-created
// QEMU VM via the qemu-guest-agent. The script is piped to "/bin/sh -e" on
// stdin, so any failing line aborts the script. No-op if vm.Provision is
// empty. Called once at creation; never on subsequent up of an existing VM.
func (c *Client) provision(name string, vm config.VM, node string, vmid int) error {
	script := strings.TrimSpace(vm.Provision)
	if script == "" {
		return nil
	}

	fmt.Printf("[%s] waiting for qemu-guest-agent\n", name)
	if err := c.waitAgent(node, vmid); err != nil {
		return err
	}

	fmt.Printf("[%s] running provision script\n", name)
	res, err := c.agentExec(node, vmid, []string{"/bin/sh", "-e"}, script)
	if err != nil {
		return fmt.Errorf("provision: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("provision script exited %d\nstdout:\n%s\nstderr:\n%s",
			res.ExitCode, res.OutData, res.ErrData)
	}
	if strings.TrimSpace(res.OutData) != "" {
		fmt.Printf("[%s] provision stdout:\n%s\n", name, strings.TrimRight(res.OutData, "\n"))
	}
	if strings.TrimSpace(res.ErrData) != "" {
		fmt.Printf("[%s] provision stderr:\n%s\n", name, strings.TrimRight(res.ErrData, "\n"))
	}
	fmt.Printf("[%s] provisioned\n", name)
	return nil
}
