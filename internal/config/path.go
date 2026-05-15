package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExpandHome resolves a leading "~/" in path to the user's home directory.
// Other forms (absolute, relative, "~user/...") are returned unchanged.
func ExpandHome(path string) (string, error) {
	if !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, path[2:]), nil
}

// ResolveConfigPath returns the actual path of the VMs config file.
// When useDiscovery is true (--config not passed), it walks a list of
// conventional locations (cwd then $HOME) with both .yml and .yaml
// extensions. When false, it tries the explicit path then the alternate
// extension (.yml ↔ .yaml) so a typo doesn't fail loudly.
func ResolveConfigPath(path string, useDiscovery bool) (string, error) {
	var candidates []string
	if useDiscovery {
		candidates = []string{
			"sabagrant.yml",
			"sabagrant.yaml",
			"~/.sabagrant.yml",
			"~/.sabagrant.yaml",
		}
	} else {
		candidates = withExtensionFallback(path)
	}
	resolved, tried, err := findFirst(candidates)
	if err != nil {
		return "", fmt.Errorf("config file not found; tried: %s", strings.Join(tried, ", "))
	}
	return resolved, nil
}

// ResolveCredentialsPath does the same for the credentials file.
func ResolveCredentialsPath(path string, useDiscovery bool) (string, error) {
	var candidates []string
	if useDiscovery {
		candidates = []string{
			"~/.sabagrant_creds.yml",
			"~/.sabagrant_creds.yaml",
		}
	} else {
		candidates = withExtensionFallback(path)
	}
	resolved, tried, err := findFirst(candidates)
	if err != nil {
		return "", fmt.Errorf("credentials file not found; tried: %s", strings.Join(tried, ", "))
	}
	return resolved, nil
}

func withExtensionFallback(path string) []string {
	out := []string{path}
	switch {
	case strings.HasSuffix(path, ".yml"):
		out = append(out, strings.TrimSuffix(path, ".yml")+".yaml")
	case strings.HasSuffix(path, ".yaml"):
		out = append(out, strings.TrimSuffix(path, ".yaml")+".yml")
	}
	return out
}

func findFirst(candidates []string) (resolved string, tried []string, err error) {
	for _, c := range candidates {
		expanded, expErr := ExpandHome(c)
		if expErr != nil {
			return "", tried, expErr
		}
		if _, statErr := os.Stat(expanded); statErr == nil {
			return expanded, tried, nil
		}
		tried = append(tried, c)
	}
	return "", tried, fmt.Errorf("not found")
}
