package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	configinfra "ssh-docker-client/internal/infra/config"
	sshinfra "ssh-docker-client/internal/infra/ssh"
	"ssh-docker-client/internal/service"
	"ssh-docker-client/internal/ui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	hosts, err := configinfra.LoadHosts("hosts.yaml")
	if err != nil {
		return err
	}
	if len(hosts) == 0 {
		return fmt.Errorf("no hosts configured in hosts.yaml")
	}

	exec := sshinfra.NewSSHExecutor()
	svc := service.NewHostService(exec)

	model := ui.New(hosts, svc)

	p := tea.NewProgram(model)
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("run TUI: %w", err)
	}
	return nil
}
