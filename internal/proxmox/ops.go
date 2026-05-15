package proxmox

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func diskName(vmType string) string {
	if vmType == TypeLXC {
		return "rootfs"
	}
	return "scsi0"
}

func findQEMUTemplate(resources []ClusterResource, name string) (vmid int, node string, err error) {
	for _, r := range resources {
		if r.Type == TypeQEMU && r.Template == 1 && r.Name == name {
			return r.VMID, r.Node, nil
		}
	}
	return 0, "", fmt.Errorf("qemu template %q not found in cluster", name)
}

func parseSizeGB(s string) (int, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "G")
	s = strings.TrimSuffix(s, "g")
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid disk_size %q (expected e.g. \"20G\"): %w", s, err)
	}
	return n, nil
}

func (c *Client) nextID() (int, error) {
	var s string
	if err := c.do("GET", "/cluster/nextid", nil, &s); err != nil {
		return 0, err
	}
	return strconv.Atoi(s)
}

// currentStatus queries the real-time status of a VM or container.
// /cluster/resources is cached and can lag ~10s after transitions,
// so it must not be used for stop/start/delete decisions.
func (c *Client) currentStatus(vmType, node string, vmid int) (string, error) {
	var s struct {
		Status string `json:"status"`
	}
	path := fmt.Sprintf("/nodes/%s/%s/%d/status/current", node, vmType, vmid)
	if err := c.do("GET", path, nil, &s); err != nil {
		return "", err
	}
	return s.Status, nil
}

func (c *Client) startResource(vmType, node string, vmid int) (string, error) {
	var upid string
	path := fmt.Sprintf("/nodes/%s/%s/%d/status/start", node, vmType, vmid)
	if err := c.do("POST", path, url.Values{}, &upid); err != nil {
		return "", err
	}
	return upid, nil
}

func (c *Client) stopResource(vmType, node string, vmid int) (string, error) {
	var upid string
	path := fmt.Sprintf("/nodes/%s/%s/%d/status/stop", node, vmType, vmid)
	if err := c.do("POST", path, url.Values{}, &upid); err != nil {
		return "", err
	}
	return upid, nil
}

func (c *Client) deleteResource(vmType, node string, vmid int) (string, error) {
	var upid string
	path := fmt.Sprintf("/nodes/%s/%s/%d?purge=1", node, vmType, vmid)
	if err := c.do("DELETE", path, nil, &upid); err != nil {
		return "", err
	}
	return upid, nil
}

func (c *Client) resizeResource(vmType, node string, vmid int, disk, size string) error {
	body := url.Values{}
	body.Set("disk", disk)
	body.Set("size", size)
	path := fmt.Sprintf("/nodes/%s/%s/%d/resize", node, vmType, vmid)
	return c.do("PUT", path, body, nil)
}

// resolveSSHKey returns the public key contents either inline (if the value
// contains whitespace, indicating a "<type> <base64> [<comment>]" string) or
// by reading the file at the given path.
func resolveSSHKey(s string) (string, error) {
	if strings.ContainsAny(s, " \t\n") {
		return strings.TrimSpace(s), nil
	}
	return readSSHKeyFile(s)
}

func readSSHKeyFile(path string) (string, error) {
	expanded, err := expandHome(path)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(expanded)
	if err != nil {
		return "", fmt.Errorf("read ssh key %s: %w", expanded, err)
	}
	return strings.TrimSpace(string(data)), nil
}

func expandHome(path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

// encodeSSHKeys URL-encodes the keys for Proxmox. We can't use url.QueryEscape
// directly because it encodes spaces as '+' and Proxmox expects '%20'.
func encodeSSHKeys(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func boolParam(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
