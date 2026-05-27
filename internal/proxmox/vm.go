package proxmox

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"sabagrant/internal/config"
)

const (
	TypeQEMU = "qemu"
	TypeLXC  = "lxc"
)

type ClusterResource struct {
	VMID     int    `json:"vmid"`
	Name     string `json:"name"`
	Node     string `json:"node"`
	Status   string `json:"status"`
	Tags     string `json:"tags"`
	Type     string `json:"type"`
	Template int    `json:"template"`
}

func listVMs(c *Client) ([]ClusterResource, error) {
	var resources []ClusterResource
	if err := c.do("GET", "/cluster/resources?type=vm", nil, &resources); err != nil {
		return nil, err
	}
	return resources, nil
}

type LookupResult int

const (
	LookupMissing LookupResult = iota
	LookupUnmanaged
	LookupManaged
)

func lookupVM(resources []ClusterResource, name string, vm config.VM) (*ClusterResource, LookupResult) {
	if vm.VMID != 0 {
		for i := range resources {
			if resources[i].VMID == vm.VMID && resources[i].Type == vm.Type {
				if hasTag(resources[i].Tags, ManagedTag) {
					return &resources[i], LookupManaged
				}
				return &resources[i], LookupUnmanaged
			}
		}
		return nil, LookupMissing
	}
	for i := range resources {
		if resources[i].Name == name && resources[i].Type == vm.Type {
			if hasTag(resources[i].Tags, ManagedTag) {
				return &resources[i], LookupManaged
			}
			return &resources[i], LookupUnmanaged
		}
	}
	return nil, LookupMissing
}

func hasTag(tags, want string) bool {
	for _, t := range strings.Split(tags, ";") {
		if t == want {
			return true
		}
	}
	return false
}

func Status(c *Client, vms map[string]config.VM) error {
	resources, err := listVMs(c)
	if err != nil {
		return err
	}

	names := make([]string, 0, len(vms))
	for n := range vms {
		names = append(names, n)
	}
	sort.Strings(names)

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tTYPE\tVMID\tNODE\tSTATUS\tIP")
	for _, n := range names {
		vm := vms[n]
		r, result := lookupVM(resources, n, vm)
		switch result {
		case LookupMissing:
			fmt.Fprintf(w, "%s\t%s\t-\t-\tmissing\t-\n", n, vm.Type)
		case LookupUnmanaged:
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\tunmanaged\t-\n", n, vm.Type, r.VMID, r.Node)
		case LookupManaged:
			ip := "-"
			if r.Status == "running" {
				ip = c.fetchIPs(vm.Type, r.Node, r.VMID)
			}
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n", n, vm.Type, r.VMID, r.Node, r.Status, ip)
		}
	}
	return w.Flush()
}

func Up(c *Client, name string, vm config.VM) error {
	resources, err := listVMs(c)
	if err != nil {
		return err
	}
	r, result := lookupVM(resources, name, vm)

	switch result {
	case LookupManaged:
		realStatus, err := c.currentStatus(vm.Type, r.Node, r.VMID)
		if err != nil {
			return fmt.Errorf("current status: %w", err)
		}
		if realStatus == "running" {
			fmt.Printf("[%s] already running (vmid=%d, node=%s)\n", name, r.VMID, r.Node)
			return nil
		}
		fmt.Printf("[%s] starting (vmid=%d, node=%s)\n", name, r.VMID, r.Node)
		upid, err := c.startResource(vm.Type, r.Node, r.VMID)
		if err != nil {
			return fmt.Errorf("start: %w", err)
		}
		return c.waitTask(r.Node, upid)
	case LookupUnmanaged:
		return fmt.Errorf("%s with vmid=%d / name=%q exists but is not managed by sabagrant; refusing to touch", vm.Type, r.VMID, r.Name)
	case LookupMissing:
		return c.create(name, vm, resources)
	}
	return nil
}

func (c *Client) create(name string, vm config.VM, resources []ClusterResource) error {
	newVMID := vm.VMID
	if newVMID == 0 {
		var err error
		newVMID, err = c.nextID()
		if err != nil {
			return fmt.Errorf("nextid: %w", err)
		}
	}

	switch vm.Type {
	case TypeQEMU:
		return c.createQEMU(name, vm, newVMID, resources)
	case TypeLXC:
		return c.createLXCFlow(name, vm, newVMID)
	}
	return fmt.Errorf("unsupported type %q", vm.Type)
}

func (c *Client) createQEMU(name string, vm config.VM, newVMID int, resources []ClusterResource) error {
	srcVMID, srcNode, err := findQEMUTemplate(resources, vm.Template)
	if err != nil {
		return err
	}

	fmt.Printf("[%s] cloning qemu %s (vmid=%d, node=%s) → vmid=%d, node=%s\n",
		name, vm.Template, srcVMID, srcNode, newVMID, vm.Node)
	upid, err := c.cloneQEMU(srcNode, srcVMID, newVMID, name, vm.Node, vm.Storage)
	if err != nil {
		return fmt.Errorf("clone: %w", err)
	}
	if err := c.waitTask(srcNode, upid); err != nil {
		return fmt.Errorf("clone task: %w", err)
	}

	fmt.Printf("[%s] applying config\n", name)
	if err := c.applyQEMUConfig(vm.Node, newVMID, vm); err != nil {
		return fmt.Errorf("apply config: %w", err)
	}

	if vm.DiskSize != "" {
		fmt.Printf("[%s] resizing scsi0 to %s\n", name, vm.DiskSize)
		if err := c.resizeResource(TypeQEMU, vm.Node, newVMID, "scsi0", vm.DiskSize); err != nil {
			return fmt.Errorf("resize: %w", err)
		}
	}

	if err := c.startAndWait(name, TypeQEMU, vm.Node, newVMID); err != nil {
		return err
	}
	return c.provision(name, vm, vm.Node, newVMID)
}

func (c *Client) createLXCFlow(name string, vm config.VM, newVMID int) error {
	ostemplate, err := c.findLXCTemplate(vm.Node, vm.Template)
	if err != nil {
		return err
	}
	sizeGB, err := parseSizeGB(vm.DiskSize)
	if err != nil {
		return err
	}

	fmt.Printf("[%s] provisioning lxc from %s → vmid=%d, node=%s\n", name, ostemplate, newVMID, vm.Node)
	upid, err := c.provisionLXC(vm.Node, newVMID, name, ostemplate, vm.Storage, sizeGB, vm)
	if err != nil {
		return fmt.Errorf("provision: %w", err)
	}
	if err := c.waitTask(vm.Node, upid); err != nil {
		return fmt.Errorf("provision task: %w", err)
	}

	return c.startAndWait(name, TypeLXC, vm.Node, newVMID)
}

func (c *Client) startAndWait(name, vmType, node string, vmid int) error {
	fmt.Printf("[%s] starting\n", name)
	upid, err := c.startResource(vmType, node, vmid)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	if err := c.waitTask(node, upid); err != nil {
		return fmt.Errorf("start task: %w", err)
	}
	fmt.Printf("[%s] up (vmid=%d, node=%s)\n", name, vmid, node)
	return nil
}

func Destroy(c *Client, name string, vm config.VM) error {
	resources, err := listVMs(c)
	if err != nil {
		return err
	}
	r, result := lookupVM(resources, name, vm)

	switch result {
	case LookupMissing:
		fmt.Printf("[%s] already gone\n", name)
		return nil
	case LookupUnmanaged:
		return fmt.Errorf("%s with vmid=%d / name=%q exists but is not tagged %q; refusing to destroy", vm.Type, r.VMID, r.Name, ManagedTag)
	case LookupManaged:
		realStatus, err := c.currentStatus(vm.Type, r.Node, r.VMID)
		if err != nil {
			return fmt.Errorf("current status: %w", err)
		}
		if realStatus == "running" {
			fmt.Printf("[%s] stopping (vmid=%d, node=%s)\n", name, r.VMID, r.Node)
			upid, err := c.stopResource(vm.Type, r.Node, r.VMID)
			if err != nil {
				return fmt.Errorf("stop: %w", err)
			}
			if err := c.waitTask(r.Node, upid); err != nil {
				return fmt.Errorf("stop task: %w", err)
			}
		}
		fmt.Printf("[%s] deleting (vmid=%d)\n", name, r.VMID)
		upid, err := c.deleteResource(vm.Type, r.Node, r.VMID)
		if err != nil {
			return fmt.Errorf("delete: %w", err)
		}
		if err := c.waitTask(r.Node, upid); err != nil {
			return fmt.Errorf("delete task: %w", err)
		}
		fmt.Printf("[%s] destroyed\n", name)
	}
	return nil
}
