package service

import (
	"context"
	"fmt"
	"strings"

	"ssh-docker-client/internal/domain"
	dockerinfra "ssh-docker-client/internal/infra/docker"
	sshinfra "ssh-docker-client/internal/infra/ssh"
)

type HostServiceImpl struct {
	Exec *sshinfra.SSHExecutor
}

func NewHostService(exec *sshinfra.SSHExecutor) *HostServiceImpl {
	return &HostServiceImpl{Exec: exec}
}

// 内部共用：只跑 nvidia-smi / npu-smi
func (s *HostServiceImpl) refreshGPU(ctx context.Context, cfg domain.HostConfig) (domain.DeviceKind, string, error) {
	gpuCmd := "sudo nvidia-smi || sudo npu-smi info"
	gpuOut, gpuErrOut, err := s.Exec.Run(ctx, cfg, gpuCmd)
	if err != nil {
		return domain.DeviceUnknown, "", fmt.Errorf("gpu/npu cmd error: %w (stderr: %s)", err, gpuErrOut)
	}
	kind := domain.DeviceUnknown
	if strings.Contains(gpuOut, "NPU") || strings.Contains(gpuOut, "npu-smi") {
		kind = domain.DeviceNPU
	} else if strings.Contains(gpuOut, "NVIDIA") || strings.Contains(gpuOut, "nvidia-smi") {
		kind = domain.DeviceGPU
	}
	return kind, gpuOut, nil
}

func (s *HostServiceImpl) RefreshGPU(ctx context.Context, cfg domain.HostConfig) (domain.DeviceKind, string, error) {
	return s.refreshGPU(ctx, cfg)
}

func (s *HostServiceImpl) RefreshAll(ctx context.Context, cfg domain.HostConfig) (domain.HostSession, error) {
	session := domain.HostSession{
		Config:     cfg,
		DeviceKind: domain.DeviceUnknown,
	}

	// 1. GPU / NPU
	kind, out, err := s.refreshGPU(ctx, cfg)
	if err != nil {
		session.LastError = err
	} else {
		session.GPUInfoRaw = out
		session.DeviceKind = kind
	}

	// 2. docker images
	imgCmd := `sudo docker images --format "{{.Repository}}\t{{.Tag}}\t{{.ID}}\t{{.CreatedSince}}\t{{.Size}}"`
	imgOut, imgErrOut, err := s.Exec.Run(ctx, cfg, imgCmd)
	if err != nil {
		return session, fmt.Errorf("docker images error: %w (stderr: %s)", err, imgErrOut)
	}
	session.Images = dockerinfra.ParseImages(imgOut)

	// 3. docker ps -a
	psCmd := `sudo docker ps -a --format "{{.ID}}\t{{.Image}}\t{{.Names}}\t{{.Status}}\t{{.Ports}}"`
	psOut, psErrOut, err := s.Exec.Run(ctx, cfg, psCmd)
	if err != nil {
		return session, fmt.Errorf("docker ps -a error: %w (stderr: %s)", err, psErrOut)
	}
	session.Containers = dockerinfra.ParseContainers(psOut)

	return session, nil
}

// 生成 sudo docker exec -it <name> bash
func (s *HostServiceImpl) BuildExecCommand(c domain.Container) string {
	name := firstName(c)
	return fmt.Sprintf("sudo docker exec -it %s bash", name)
}

// 生成 sudo docker restart <name>
func (s *HostServiceImpl) BuildRestartCommand(c domain.Container) string {
	name := firstName(c)
	return fmt.Sprintf("sudo docker restart %s", name)
}

func firstName(c domain.Container) string {
	if len(c.Names) > 0 && c.Names[0] != "" {
		return c.Names[0]
	}
	// fallback：没有名字就用 ID
	if c.ContainerID != "" {
		return c.ContainerID
	}
	return "UNKNOWN"
}
