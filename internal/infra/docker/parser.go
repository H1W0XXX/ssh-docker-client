package dockerinfra

import (
	"strings"

	"ssh-docker-client/internal/domain"
)

// 解析 docker images --format "{{.Repository}}\t{{.Tag}}\t{{.ID}}\t{{.CreatedSince}}\t{{.Size}}"
func ParseImages(output string) []domain.DockerImage {
	lines := strings.Split(output, "\n")
	images := make([]domain.DockerImage, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}
		img := domain.DockerImage{
			Repository: parts[0],
			Tag:        parts[1],
			ImageID:    parts[2],
			Created:    parts[3],
			Size:       parts[4],
		}
		images = append(images, img)
	}
	return images
}

// 解析 docker ps -a --format "{{.ID}}\t{{.Image}}\t{{.Names}}\t{{.Status}}\t{{.Ports}}"
func ParseContainers(output string) []domain.Container {
	lines := strings.Split(output, "\n")
	containers := make([]domain.Container, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 4 {
			continue
		}

		namesField := ""
		if len(parts) >= 3 {
			namesField = parts[2]
		}
		names := []string{}
		if namesField != "" {
			// docker Names 默认逗号分隔多名字
			for _, n := range strings.Split(namesField, ",") {
				n = strings.TrimSpace(n)
				if n != "" {
					names = append(names, n)
				}
			}
		}

		ports := ""
		if len(parts) >= 5 {
			ports = parts[4]
		}

		c := domain.Container{
			ContainerID: parts[0],
			Image:       parts[1],
			Names:       names,
			Status:      parts[3],
			Ports:       ports,
		}
		containers = append(containers, c)
	}
	return containers
}
