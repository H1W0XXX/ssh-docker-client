package main

import (
	"fmt"
	"os"

	"ssh-docker-client/internal/httpui"
	configinfra "ssh-docker-client/internal/infra/config"
	sshinfra "ssh-docker-client/internal/infra/ssh"
	"ssh-docker-client/internal/service"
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

	srv := httpui.NewServer(hosts, svc)
	return srv.Run()
}
