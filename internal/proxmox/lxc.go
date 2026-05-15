package proxmox

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"sabagrant/internal/config"
)

// findLXCTemplate searches every storage on the given node that supports
// "vztmpl" content for an LXC OS template matching name. name may be either
// the full volid (e.g. "local:vztmpl/debian-12-...tar.zst") or just the
// filename ("debian-12-...tar.zst").
func (c *Client) findLXCTemplate(node, name string) (string, error) {
	type storageEntry struct {
		Storage string `json:"storage"`
		Content string `json:"content"`
	}
	var storages []storageEntry
	if err := c.do("GET", fmt.Sprintf("/nodes/%s/storage", node), nil, &storages); err != nil {
		return "", err
	}

	type templateEntry struct {
		VolID string `json:"volid"`
	}
	var searched []string
	for _, s := range storages {
		if !strings.Contains(s.Content, "vztmpl") {
			continue
		}
		searched = append(searched, s.Storage)
		var contents []templateEntry
		path := fmt.Sprintf("/nodes/%s/storage/%s/content?content=vztmpl", node, s.Storage)
		if err := c.do("GET", path, nil, &contents); err != nil {
			return "", err
		}
		for _, t := range contents {
			if t.VolID == name || strings.HasSuffix(t.VolID, "/"+name) {
				return t.VolID, nil
			}
		}
	}
	return "", fmt.Errorf("LXC template %q not found on node %s (searched storages: %s)", name, node, strings.Join(searched, ", "))
}

// provisionLXC creates an LXC container from an OS template (vztmpl) in a
// single POST /nodes/{node}/lxc call. Unlike the QEMU flow (clone + config +
// resize), Proxmox accepts every parameter at creation time, including
// ssh-public-keys, hostname, network and rootfs size.
func (c *Client) provisionLXC(node string, vmid int, hostname, ostemplate, storage string, sizeGB int, vm config.VM) (string, error) {
	body := url.Values{}
	body.Set("vmid", strconv.Itoa(vmid))
	body.Set("ostemplate", ostemplate)
	body.Set("hostname", hostname)
	body.Set("rootfs", fmt.Sprintf("%s:%d", storage, sizeGB))

	if vm.Cores > 0 {
		body.Set("cores", strconv.Itoa(vm.Cores))
	}
	if vm.Memory > 0 {
		body.Set("memory", strconv.Itoa(vm.Memory))
	}
	if vm.Swap > 0 {
		body.Set("swap", strconv.Itoa(vm.Swap))
	}
	if vm.Unprivileged != nil {
		body.Set("unprivileged", boolParam(*vm.Unprivileged))
	}
	if vm.Nested != nil && *vm.Nested {
		body.Set("features", "nesting=1")
	}

	netParts := []string{"name=eth0", "bridge=" + vm.Network.Bridge}
	switch vm.Network.Mode {
	case "static":
		netParts = append(netParts, "ip="+vm.Network.IP)
		if vm.Network.Gateway != "" {
			netParts = append(netParts, "gw="+vm.Network.Gateway)
		}
	case "dhcp":
		netParts = append(netParts, "ip=dhcp")
	default:
		return "", fmt.Errorf("unsupported network mode %q", vm.Network.Mode)
	}
	body.Set("net0", strings.Join(netParts, ","))

	if vm.Network.Mode == "static" && len(vm.Network.DNS) > 0 {
		body.Set("nameserver", strings.Join(vm.Network.DNS, " "))
	}

	if vm.SSHAuthorizedKeys != "" {
		keyData, err := resolveSSHKey(vm.SSHAuthorizedKeys)
		if err != nil {
			return "", err
		}
		// LXC expects ssh-public-keys in plain OpenSSH format (one key per line).
		// The standard form encoder handles transport escaping; do NOT
		// pre-URL-encode like QEMU's sshkeys parameter requires.
		body.Set("ssh-public-keys", keyData)
	}

	tags := append([]string{}, vm.Tags...)
	if !contains(tags, ManagedTag) {
		tags = append(tags, ManagedTag)
	}
	body.Set("tags", strings.Join(tags, ";"))

	var upid string
	path := fmt.Sprintf("/nodes/%s/lxc", node)
	if err := c.do("POST", path, body, &upid); err != nil {
		return "", err
	}
	return upid, nil
}
