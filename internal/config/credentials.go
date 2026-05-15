package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Credentials struct {
	URL      string `yaml:"url"`
	TokenID  string `yaml:"token_id"`
	Secret   string `yaml:"secret"`
	Insecure bool   `yaml:"insecure,omitempty"`
}

func LoadCredentials(path string) (*Credentials, error) {
	expanded, err := ExpandHome(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(expanded)
	if err != nil {
		return nil, fmt.Errorf("read credentials: %w", err)
	}
	var c Credentials
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse credentials: %w", err)
	}
	if c.URL == "" || c.TokenID == "" || c.Secret == "" {
		return nil, fmt.Errorf("credentials: url, token_id, and secret are required")
	}
	return &c, nil
}
