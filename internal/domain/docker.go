package domain

// docker images 行
type DockerImage struct {
	Repository string
	Tag        string
	ImageID    string
	Created    string
	Size       string
}

// docker ps -a 行
type Container struct {
	ContainerID string
	Image       string
	Names       []string
	Status      string
	Ports       string
}
