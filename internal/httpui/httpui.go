package httpui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"

	"ssh-docker-client/internal/domain"
)

//go:embed index.html
var indexHTML string

type Server struct {
	hosts []domain.HostConfig
	svc   domain.HostService
}

func NewServer(hosts []domain.HostConfig, svc domain.HostService) *Server {
	return &Server{
		hosts: hosts,
		svc:   svc,
	}
}

func (s *Server) Run() error {
	mux := http.NewServeMux()

	// 静态页面
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, indexHTML)
	})

	// 返回 host 列表
	mux.HandleFunc("/api/hosts", func(w http.ResponseWriter, r *http.Request) {
		type hostInfo struct {
			Index int    `json:"index"`
			Name  string `json:"name"`
			User  string `json:"user"`
			Host  string `json:"host"`
			Port  int    `json:"port"`
		}
		res := make([]hostInfo, len(s.hosts))
		for i, h := range s.hosts {
			res[i] = hostInfo{
				Index: i,
				Name:  h.Name,
				User:  h.User,
				Host:  h.Host,
				Port:  h.Port,
			}
		}
		writeJSON(w, res)
	})

	// ✅ GPU-only 刷新（独立一个 handler，不能放到 /api/refresh 里面）
	mux.HandleFunc("/api/gpu", func(w http.ResponseWriter, r *http.Request) {
		idxStr := r.URL.Query().Get("idx")
		if idxStr == "" {
			http.Error(w, "missing idx", http.StatusBadRequest)
			return
		}
		idx, err := strconv.Atoi(idxStr)
		if err != nil || idx < 0 || idx >= len(s.hosts) {
			http.Error(w, "invalid idx", http.StatusBadRequest)
			return
		}
		cfg := s.hosts[idx]
		kind, out, err := s.svc.RefreshGPU(r.Context(), cfg)
		if err != nil {
			writeJSON(w, map[string]any{
				"ok":    false,
				"error": err.Error(),
			})
			return
		}
		writeJSON(w, map[string]any{
			"ok":      true,
			"device":  kind,
			"gpuInfo": out,
		})
	})

	// 刷新某个 host 的全量数据（GPU + images + containers）
	mux.HandleFunc("/api/refresh", func(w http.ResponseWriter, r *http.Request) {
		idxStr := r.URL.Query().Get("idx")
		if idxStr == "" {
			http.Error(w, "missing idx", http.StatusBadRequest)
			return
		}
		idx, err := strconv.Atoi(idxStr)
		if err != nil || idx < 0 || idx >= len(s.hosts) {
			http.Error(w, "invalid idx", http.StatusBadRequest)
			return
		}

		cfg := s.hosts[idx]
		session, err := s.svc.RefreshAll(r.Context(), cfg)
		if err != nil {
			writeJSON(w, map[string]any{
				"ok":    false,
				"error": err.Error(),
			})
			return
		}

		// 把容器附带上 exec / restart 命令，方便前端直接复制
		type containerResp struct {
			domain.Container
			ExecCmd    string `json:"execCmd"`
			RestartCmd string `json:"restartCmd"`
		}
		containers := make([]containerResp, len(session.Containers))
		for i, c := range session.Containers {
			containers[i] = containerResp{
				Container:  c,
				ExecCmd:    s.svc.BuildExecCommand(c),
				RestartCmd: s.svc.BuildRestartCommand(c),
			}
		}

		resp := map[string]any{
			"ok":         true,
			"hostName":   cfg.Name,
			"device":     session.DeviceKind,
			"gpuInfo":    session.GPUInfoRaw,
			"images":     session.Images,
			"containers": containers,
		}
		writeJSON(w, resp)
	})

	// 选一个本地端口
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := ln.Addr().String()
	url := "http://" + addr + "/"

	// 自动打开浏览器
	if err := openBrowser(url); err != nil {
		fmt.Printf("自动打开浏览器失败，请手动打开：%s\n错误：%v\n", url, err)
	} else {
		fmt.Printf("已在浏览器中打开：%s\n", url)
	}

	// 真正开始服务
	return http.Serve(ln, mux)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
