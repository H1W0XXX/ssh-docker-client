package domain

type AuthMethod string

const (
	AuthPassword   AuthMethod = "password"
	AuthPrivateKey AuthMethod = "private_key"
)

type DeviceKind string

const (
	DeviceUnknown DeviceKind = "unknown"
	DeviceGPU     DeviceKind = "gpu"
	DeviceNPU     DeviceKind = "npu"
)

// 用户配置的主机连接方式
type HostConfig struct {
	Name       string     `yaml:"name"`
	Host       string     `yaml:"host"`
	Port       int        `yaml:"port"`
	User       string     `yaml:"user"`
	Auth       AuthMethod `yaml:"auth"`
	Password   string     `yaml:"password,omitempty"`   // 密码登录
	KeyPath    string     `yaml:"keyPath,omitempty"`    // 私钥路径
	Passphrase string     `yaml:"passphrase,omitempty"` // 私钥密码（先不实现）
}

// 一次刷新后的主机完整状态
type HostSession struct {
	Config     HostConfig
	DeviceKind DeviceKind

	GPUInfoRaw string
	Images     []DockerImage
	Containers []Container

	LastError error
}
