package configinfra

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"ssh-docker-client/internal/domain"
)

func LoadHosts(path string) ([]domain.HostConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read hosts config: %w", err)
	}
	var hosts []domain.HostConfig
	if err := yaml.Unmarshal(data, &hosts); err != nil {
		return nil, fmt.Errorf("unmarshal hosts yaml: %w", err)
	}
	// 默认 port
	for i := range hosts {
		if hosts[i].Port == 0 {
			hosts[i].Port = 22
		}
	}
	return hosts, nil
}
