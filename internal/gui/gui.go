package gui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"ssh-docker-client/internal/domain"
)

type hostData struct {
	cfg     domain.HostConfig
	session *domain.HostSession
	err     error
}

type uiState struct {
	hosts   []hostData
	active  int
	selIdx  int // 当前选中的容器下标
	svc     domain.HostService
	status  *widget.Label
	gpuBox  *widget.Entry
	imgBox  *widget.Entry
	contLst *widget.List
	win     fyne.Window
}

func Run(hosts []domain.HostConfig, svc domain.HostService) error {
	a := app.New()
	w := a.NewWindow("SSH Docker Client")

	// 初始化状态
	state := &uiState{
		hosts:  make([]hostData, len(hosts)),
		active: 0,
		selIdx: 0,
		svc:    svc,
		status: widget.NewLabel("就绪"),
	}

	for i, h := range hosts {
		state.hosts[i] = hostData{cfg: h}
	}
	state.win = w

	// 左侧 host 列表
	hostList := widget.NewList(
		func() int { return len(state.hosts) },
		func() fyne.CanvasObject { return widget.NewLabel("host") },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			lbl := o.(*widget.Label)
			lbl.SetText(state.hosts[i].cfg.Name)
		},
	)

	hostList.OnSelected = func(id widget.ListItemID) {
		state.active = int(id)
		state.selIdx = 0
		state.refreshCurrentHost()
	}

	// 右侧三个区域控件
	state.gpuBox = widget.NewMultiLineEntry()
	state.gpuBox.SetPlaceHolder("设备信息（nvidia-smi / npu-smi info）")
	state.gpuBox.Disable()

	state.imgBox = widget.NewMultiLineEntry()
	state.imgBox.SetPlaceHolder("docker images 输出")
	state.imgBox.Disable()

	// 容器列表
	state.contLst = widget.NewList(
		func() int {
			cur := state.currentHost()
			if cur.session == nil {
				return 0
			}
			return len(cur.session.Containers)
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("container")
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			lbl := o.(*widget.Label)
			cur := state.currentHost()
			if cur.session == nil || i >= widget.ListItemID(len(cur.session.Containers)) {
				lbl.SetText("")
				return
			}
			c := cur.session.Containers[i]
			name := "<none>"
			if len(c.Names) > 0 {
				name = c.Names[0]
			}
			lbl.SetText(fmt.Sprintf("%s | %s | %s", c.ContainerID, name, c.Status))
		},
	)

	state.contLst.OnSelected = func(id widget.ListItemID) {
		state.selIdx = int(id)
	}

	// 按钮：复制 exec / restart
	btnExec := widget.NewButton("复制 exec 命令", func() {
		state.copyExec()
	})
	btnRestart := widget.NewButton("复制 restart 命令", func() {
		state.copyRestart()
	})
	btnRefresh := widget.NewButton("刷新当前主机", func() {
		state.refreshCurrentHost()
	})

	// 右侧布局
	right := container.NewVBox(
		widget.NewLabel("设备信息 (nvidia-smi / npu-smi info)："),
		state.gpuBox,
		widget.NewSeparator(),
		widget.NewLabel("镜像列表 (sudo docker images)："),
		state.imgBox,
		widget.NewSeparator(),
		widget.NewLabel("容器列表 (sudo docker ps -a)："),
		state.contLst,
		container.NewHBox(
			btnExec,
			btnRestart,
			layout.NewSpacer(),
			btnRefresh,
		),
		state.status,
	)

	// 总布局：左 list + 右面板
	root := container.NewHSplit(hostList, right)
	root.SetOffset(0.2)

	w.SetContent(root)
	w.Resize(fyne.NewSize(1200, 700))

	// 默认选中第一个 host 并刷新
	if len(state.hosts) > 0 {
		hostList.Select(0)
		state.refreshCurrentHost()
	}

	w.ShowAndRun()
	return nil
}

/* ---------- uiState 方法 ---------- */

func (s *uiState) setStatus(format string, args ...interface{}) {
	text := fmt.Sprintf(format, args...)
	s.status.SetText(text)
}

func (s *uiState) currentHost() *hostData {
	if len(s.hosts) == 0 {
		return nil
	}
	if s.active < 0 {
		s.active = 0
	}
	if s.active >= len(s.hosts) {
		s.active = len(s.hosts) - 1
	}
	return &s.hosts[s.active]
}

func (s *uiState) refreshCurrentHost() {
	h := s.currentHost()
	if h == nil {
		return
	}
	s.setStatus("正在刷新主机 %s ...", h.cfg.Name)

	// 为简单起见，先同步调用；后面你嫌卡我们再做异步 goroutine + RunOnMain
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	session, err := s.svc.RefreshAll(ctx, h.cfg)
	if err != nil {
		h.err = err
		h.session = nil
		s.setStatus("刷新主机 %s 失败: %v", h.cfg.Name, err)
		s.gpuBox.SetText("")
		s.imgBox.SetText("")
		s.contLst.Refresh()
		return
	}
	h.err = nil
	h.session = &session
	s.setStatus("主机 %s 刷新完成", h.cfg.Name)

	// 更新 UI
	s.updateGPUBox()
	s.updateImagesBox()
	s.contLst.Refresh()
}

func (s *uiState) updateGPUBox() {
	h := s.currentHost()
	if h == nil || h.session == nil {
		s.gpuBox.SetText("")
		return
	}
	out := h.session.GPUInfoRaw
	if out == "" {
		s.gpuBox.SetText("(无输出或命令失败)")
		return
	}
	// 避免太长，可以简单截断
	lines := strings.Split(out, "\n")
	if len(lines) > 30 {
		out = strings.Join(lines[:30], "\n") + "\n... (内容已截断)"
	}
	s.gpuBox.SetText(out)
}

func (s *uiState) updateImagesBox() {
	h := s.currentHost()
	if h == nil || h.session == nil {
		s.imgBox.SetText("")
		return
	}
	if len(h.session.Images) == 0 {
		s.imgBox.SetText("(没有镜像)")
		return
	}
	var b strings.Builder
	for _, img := range h.session.Images {
		fmt.Fprintf(&b, "%-30s %-20s %-20s %-15s %s\n",
			img.Repository, img.Tag, img.ImageID, img.Created, img.Size)
	}
	s.imgBox.SetText(b.String())
}

func (s *uiState) currentContainer() *domain.Container {
	h := s.currentHost()
	if h == nil || h.session == nil {
		return nil
	}
	if len(h.session.Containers) == 0 {
		return nil
	}
	if s.selIdx < 0 {
		s.selIdx = 0
	}
	if s.selIdx >= len(h.session.Containers) {
		s.selIdx = len(h.session.Containers) - 1
	}
	return &h.session.Containers[s.selIdx]
}

func (s *uiState) copyExec() {
	c := s.currentContainer()
	if c == nil {
		s.setStatus("没有可用的容器")
		return
	}
	cmd := s.svc.BuildExecCommand(*c)
	s.win.Clipboard().SetContent(cmd)
	s.setStatus("已复制 exec 命令: %s", cmd)
}

func (s *uiState) copyRestart() {
	c := s.currentContainer()
	if c == nil {
		s.setStatus("没有可用的容器")
		return
	}
	cmd := s.svc.BuildRestartCommand(*c)
	s.win.Clipboard().SetContent(cmd)
	s.setStatus("已复制 restart 命令: %s", cmd)
}
