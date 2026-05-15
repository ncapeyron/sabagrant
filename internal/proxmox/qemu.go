package proxmox

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"sabagrant/internal/config"
)

func (c *Client) cloneQEMU(srcNode string, srcVMID, newVMID int, name, targetNode, storage string) (string, error) {
	body := url.Values{}
	body.Set("newid", strconv.Itoa(newVMID))
	body.Set("name", name)
	body.Set("full", "1")
	if targetNode != "" && targetNode != srcNode {
		body.Set("target", targetNode)
	}
	if storage != "" {
		body.Set("storage", storage)
	}
	var upid string
	path := fmt.Sprintf("/nodes/%s/qemu/%d/clone", srcNode, srcVMID)
	if err := c.do("POST", path, body, &upid); err != nil {
		return "", err
	}
	return upid, nil
}

func (c *Client) applyQEMUConfig(node string, vmid int, vm config.VM) error {
	body := url.Values{}
	if vm.Cores > 0 {
		body.Set("cores", strconv.Itoa(vm.Cores))
	}
	if vm.Memory > 0 {
		body.Set("memory", strconv.Itoa(vm.Memory))
	}

	body.Set("net0", fmt.Sprintf("virtio,bridge=%s", vm.Network.Bridge))

	switch vm.Network.Mode {
	case "static":
		ipcfg := fmt.Sprintf("ip=%s", vm.Network.IP)
		if vm.Network.Gateway != "" {
			ipcfg += ",gw=" + vm.Network.Gateway
		}
		body.Set("ipconfig0", ipcfg)
		if len(vm.Network.DNS) > 0 {
			body.Set("nameserver", strings.Join(vm.Network.DNS, " "))
		}
	case "dhcp":
		body.Set("ipconfig0", "ip=dhcp")
	default:
		return fmt.Errorf("unsupported network mode %q", vm.Network.Mode)
	}

	if vm.CIUser != "" {
		body.Set("ciuser", vm.CIUser)
	}
	if vm.SSHAuthorizedKeys != "" {
		keyData, err := resolveSSHKey(vm.SSHAuthorizedKeys)
		if err != nil {
			return err
		}
		body.Set("sshkeys", encodeSSHKeys(keyData))
	}

	tags := append([]string{}, vm.Tags...)
	if !contains(tags, ManagedTag) {
		tags = append(tags, ManagedTag)
	}
	body.Set("tags", strings.Join(tags, ";"))

	path := fmt.Sprintf("/nodes/%s/qemu/%d/config", node, vmid)
	return c.do("PUT", path, body, nil)
}
