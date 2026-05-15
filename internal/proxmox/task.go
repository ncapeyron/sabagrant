package proxmox

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type taskStatus struct {
	Status     string `json:"status"`
	ExitStatus string `json:"exitstatus"`
}

func (c *Client) waitTask(node, upid string) error {
	deadline := time.Now().Add(10 * time.Minute)
	delay := time.Second
	for {
		var st taskStatus
		path := fmt.Sprintf("/nodes/%s/tasks/%s/status", node, upid)
		if err := c.do("GET", path, nil, &st); err != nil {
			return fmt.Errorf("poll task %s: %w", upid, err)
		}
		if st.Status == "stopped" {
			if st.ExitStatus == "OK" {
				return nil
			}
			if strings.HasPrefix(st.ExitStatus, "WARNINGS:") {
				fmt.Fprintf(os.Stderr, "warning: task %s finished with %s\n", upid, st.ExitStatus)
				return nil
			}
			return fmt.Errorf("task %s failed: %s", upid, st.ExitStatus)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("task %s timed out after 10m", upid)
		}
		time.Sleep(delay)
		if delay < 5*time.Second {
			delay += time.Second
		}
	}
}
