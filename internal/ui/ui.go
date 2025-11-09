package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"ssh-docker-client/internal/domain"
)

type hostState struct {
	cfg     domain.HostConfig
	loading bool
	session *domain.HostSession
	err     error
}

type Model struct {
	hosts  []hostState
	active int // 当前选中的 host 下标
	selIdx int // 当前容器列表选择下标
	status string

	svc domain.HostService
}

// 外部创建 UI 模型
func New(hosts []domain.HostConfig, svc domain.HostService) *Model {
	hs := make([]hostState, len(hosts))
	for i, h := range hosts {
		hs[i] = hostState{cfg: h, loading: true}
	}
	return &Model{
		hosts:  hs,
		active: 0,
		selIdx: 0,
		svc:    svc,
		status: "按 r 刷新当前主机，左右切换主机，↑↓ 选容器，e 复制 exec，r 复制 restart，q 退出",
	}
}

/* ------------ tea.Model 接口实现 ------------ */

func (m *Model) Init() tea.Cmd {
	// 程序启动时，所有主机一起刷新一遍
	cmds := make([]tea.Cmd, 0, len(m.hosts))
	for i := range m.hosts {
		cmds = append(cmds, m.refreshHostCmd(i))
	}
	return tea.Batch(cmds...)
}

type refreshHostMsg struct {
	index   int
	session *domain.HostSession
	err     error
}

func (m *Model) refreshHostCmd(idx int) tea.Cmd {
	cfg := m.hosts[idx].cfg
	svc := m.svc

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		s, err := svc.RefreshAll(ctx, cfg)
		// 注意：要用指针，不然复制一份会浪费
		return refreshHostMsg{
			index:   idx,
			session: &s,
			err:     err,
		}
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "left", "h":
			if m.active > 0 {
				m.active--
				m.selIdx = 0
			}
		case "right", "l":
			if m.active < len(m.hosts)-1 {
				m.active++
				m.selIdx = 0
			}

		case "up", "k":
			if m.selIdx > 0 {
				m.selIdx--
			}
		case "down", "j":
			cur := m.currentHost()
			if cur.session != nil && m.selIdx < len(cur.session.Containers)-1 {
				m.selIdx++
			}

		case "r":
			// 小写 r：刷新当前主机
			idx := m.active
			m.hosts[idx].loading = true
			m.hosts[idx].err = nil
			return m, m.refreshHostCmd(idx)

		case "e":
			// 复制 exec command
			cur := m.currentHost()
			if cur.session != nil && len(cur.session.Containers) > 0 {
				if m.selIdx >= len(cur.session.Containers) {
					m.selIdx = len(cur.session.Containers) - 1
				}
				c := cur.session.Containers[m.selIdx]
				cmd := m.svc.BuildExecCommand(c)
				if err := clipboard.WriteAll(cmd); err != nil {
					m.status = fmt.Sprintf("复制 exec 命令失败: %v", err)
				} else {
					m.status = "已复制 exec 命令到剪贴板"
				}
			}

		case "R":
			// 复制 restart command
			cur := m.currentHost()
			if cur.session != nil && len(cur.session.Containers) > 0 {
				if m.selIdx >= len(cur.session.Containers) {
					m.selIdx = len(cur.session.Containers) - 1
				}
				c := cur.session.Containers[m.selIdx]
				cmd := m.svc.BuildRestartCommand(c)
				if err := clipboard.WriteAll(cmd); err != nil {
					m.status = fmt.Sprintf("复制 restart 命令失败: %v", err)
				} else {
					m.status = "已复制 restart 命令到剪贴板"
				}
			}
		}

	case refreshHostMsg:
		if msg.index >= 0 && msg.index < len(m.hosts) {
			h := &m.hosts[msg.index]
			h.loading = false
			h.err = msg.err
			if msg.err == nil && msg.session != nil {
				h.session = msg.session
				m.status = fmt.Sprintf("主机 %s 刷新完成", h.cfg.Name)
			} else if msg.err != nil {
				m.status = fmt.Sprintf("主机 %s 刷新失败: %v", h.cfg.Name, msg.err)
			}
		}

	}
	return m, nil
}

func (m *Model) View() string {
	if len(m.hosts) == 0 {
		return "没有配置任何主机\n"
	}

	var b strings.Builder

	// 顶部 tab
	b.WriteString(renderTabs(m.hosts, m.active))
	b.WriteString("\n\n")

	cur := m.currentHost()

	if cur.loading {
		b.WriteString("正在刷新主机数据，请稍候...\n")
	} else if cur.err != nil {
		b.WriteString(fmt.Sprintf("刷新失败：%v\n\n", cur.err))
	}

	// 1. GPU/NPU 区
	b.WriteString("=== [1] 设备信息 (nvidia-smi / npu-smi info) ===\n")
	if cur.session == nil || cur.session.GPUInfoRaw == "" {
		b.WriteString("(无输出或命令失败)\n\n")
	} else {
		// 为了不刷屏，只显示前几行，后面加 "..."
		lines := strings.Split(cur.session.GPUInfoRaw, "\n")
		maxLines := 15
		if len(lines) < maxLines {
			maxLines = len(lines)
		}
		for i := 0; i < maxLines; i++ {
			b.WriteString(lines[i])
			b.WriteString("\n")
		}
		if len(lines) > maxLines {
			b.WriteString("... (内容已截断)\n")
		}
		b.WriteString("\n")
	}

	// 2. docker images
	b.WriteString("=== [2] sudo docker images ===\n")
	if cur.session == nil || len(cur.session.Images) == 0 {
		b.WriteString("(没有镜像)\n\n")
	} else {
		for _, img := range cur.session.Images {
			line := fmt.Sprintf("%-30s %-20s %-20s %-15s %s",
				img.Repository, img.Tag, img.ImageID, img.Created, img.Size)
			b.WriteString(line)
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	// 3. docker ps -a
	b.WriteString("=== [3] sudo docker ps -a ===\n")
	if cur.session == nil || len(cur.session.Containers) == 0 {
		b.WriteString("(没有容器)\n")
	} else {
		for i, c := range cur.session.Containers {
			name := "<none>"
			if len(c.Names) > 0 {
				name = c.Names[0]
			}
			prefix := "  "
			if i == m.selIdx {
				prefix = "> "
			}
			line := fmt.Sprintf("%s%-12s %-20s %-25s %-20s %s",
				prefix, c.ContainerID, name, c.Image, c.Status, c.Ports)
			b.WriteString(line)
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString("当前容器操作：e = 复制 exec 命令，R = 复制 restart 命令\n")
	}

	// 底部状态栏
	b.WriteString("\n")
	b.WriteString(renderStatusBar(m.status))

	return b.String()
}

func (m *Model) currentHost() hostState {
	if len(m.hosts) == 0 {
		return hostState{}
	}
	if m.active < 0 {
		m.active = 0
	}
	if m.active >= len(m.hosts) {
		m.active = len(m.hosts) - 1
	}
	return m.hosts[m.active]
}

/* ------------ 一些简单样式 ------------ */

var (
	tabActiveStyle   = lipgloss.NewStyle().Bold(true).Underline(true)
	tabInactiveStyle = lipgloss.NewStyle().Faint(true)
	statusStyle      = lipgloss.NewStyle().Faint(true)
)

func renderTabs(hosts []hostState, active int) string {
	parts := make([]string, len(hosts))
	for i, h := range hosts {
		label := fmt.Sprintf(" %s ", h.cfg.Name)
		if i == active {
			parts[i] = tabActiveStyle.Render(label)
		} else {
			parts[i] = tabInactiveStyle.Render(label)
		}
	}
	return strings.Join(parts, " ")
}

func renderStatusBar(text string) string {
	// 简单加个时间戳
	t := time.Now().Format("15:04:05")
	return statusStyle.Render(fmt.Sprintf("[%s] %s", t, text))
}
