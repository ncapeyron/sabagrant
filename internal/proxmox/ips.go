package proxmox

import (
	"fmt"
	"strings"
)

// fetchIPs returns a comma-separated list of IPv4 addresses for a running
// VM/container, or "-" if none can be determined. Errors (agent not running,
// no interfaces yet) are swallowed: status display must never fail because
// of one unreachable VM.
func (c *Client) fetchIPs(vmType, node string, vmid int) string {
	switch vmType {
	case TypeLXC:
		return c.lxcIPs(node, vmid)
	case TypeQEMU:
		return c.qemuIPs(node, vmid)
	}
	return "-"
}

func (c *Client) lxcIPs(node string, vmid int) string {
	var ifaces []struct {
		Name string `json:"name"`
		Inet string `json:"inet"`
	}
	path := fmt.Sprintf("/nodes/%s/lxc/%d/interfaces", node, vmid)
	if err := c.do("GET", path, nil, &ifaces); err != nil {
		return "-"
	}
	var ips []string
	for _, i := range ifaces {
		if i.Name == "lo" || i.Inet == "" {
			continue
		}
		ip := i.Inet
		if idx := strings.Index(ip, "/"); idx >= 0 {
			ip = ip[:idx]
		}
		ips = append(ips, ip)
	}
	if len(ips) == 0 {
		return "-"
	}
	return strings.Join(ips, ",")
}

func (c *Client) qemuIPs(node string, vmid int) string {
	var resp struct {
		Result []struct {
			Name      string `json:"name"`
			Addresses []struct {
				Type string `json:"ip-address-type"`
				IP   string `json:"ip-address"`
			} `json:"ip-addresses"`
		} `json:"result"`
	}
	path := fmt.Sprintf("/nodes/%s/qemu/%d/agent/network-get-interfaces", node, vmid)
	if err := c.do("GET", path, nil, &resp); err != nil {
		return "-"
	}
	var ips []string
	for _, iface := range resp.Result {
		if iface.Name == "lo" {
			continue
		}
		for _, a := range iface.Addresses {
			if a.Type != "ipv4" {
				continue
			}
			if strings.HasPrefix(a.IP, "127.") || strings.HasPrefix(a.IP, "169.254.") {
				continue
			}
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return "-"
	}
	return strings.Join(ips, ",")
}
