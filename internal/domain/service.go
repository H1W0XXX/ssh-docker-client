package domain

import "context"

// 面向上层的服务接口（UI/CLI 都用这个）
type HostService interface {
	RefreshAll(ctx context.Context, cfg HostConfig) (HostSession, error)

	BuildExecCommand(c Container) string
	BuildRestartCommand(c Container) string

	// 新增：只刷新 GPU/NPU 信息
	RefreshGPU(ctx context.Context, cfg HostConfig) (DeviceKind, string, error)
}
