package sshinfra

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"ssh-docker-client/internal/domain"
)

type SSHExecutor struct {
	mu      sync.Mutex
	clients map[string]*ssh.Client
}

func NewSSHExecutor() *SSHExecutor {
	return &SSHExecutor{
		clients: make(map[string]*ssh.Client),
	}
}

// key: user@host:port
func clientKey(cfg domain.HostConfig) string {
	return fmt.Sprintf("%s@%s:%d", cfg.User, cfg.Host, cfg.Port)
}

func (e *SSHExecutor) getClient(ctx context.Context, cfg domain.HostConfig) (*ssh.Client, error) {
	key := clientKey(cfg)

	e.mu.Lock()
	if c, ok := e.clients[key]; ok {
		e.mu.Unlock()
		return c, nil
	}
	e.mu.Unlock()

	// 构造 ssh.ClientConfig
	authMethods := []ssh.AuthMethod{}
	switch cfg.Auth {
	case domain.AuthPassword:
		authMethods = append(authMethods, ssh.Password(cfg.Password))
	case domain.AuthPrivateKey:
		if cfg.KeyPath == "" {
			return nil, fmt.Errorf("keyPath is empty for host %s", cfg.Name)
		}
		absPath, err := expandPath(cfg.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("expand key path: %w", err)
		}
		keyBytes, err := os.ReadFile(absPath)
		if err != nil {
			return nil, fmt.Errorf("read private key: %w", err)
		}
		signer, err := ssh.ParsePrivateKey(keyBytes)
		if err != nil {
			return nil, fmt.Errorf("parse private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	default:
		return nil, fmt.Errorf("unsupported auth method: %s", cfg.Auth)
	}

	sshConfig := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 先简单处理，后面你要严格校验可以再改
		Timeout:         5 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)

	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
	}

	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	ncc, chans, reqs, err := ssh.NewClientConn(conn, addr, sshConfig)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ssh handshake: %w", err)
	}
	client := ssh.NewClient(ncc, chans, reqs)

	e.mu.Lock()
	e.clients[key] = client
	e.mu.Unlock()

	return client, nil
}

func expandPath(p string) (string, error) {
	if len(p) > 0 && p[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, p[1:]), nil
	}
	return p, nil
}

// Run 在远程执行命令，返回 stdout, stderr
func (e *SSHExecutor) Run(ctx context.Context, cfg domain.HostConfig, cmd string) (string, string, error) {
	client, err := e.getClient(ctx, cfg)
	if err != nil {
		return "", "", err
	}

	session, err := client.NewSession()
	if err != nil {
		return "", "", fmt.Errorf("new session: %w", err)
	}
	defer session.Close()

	var stdoutBuf, stderrBuf bytes.Buffer
	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		return "", "", err
	}
	stderrPipe, err := session.StderrPipe()
	if err != nil {
		return "", "", err
	}

	// 并发读取 stdout/stderr
	wg := sync.WaitGroup{}
	wg.Add(2)

	go func() {
		defer wg.Done()
		_, _ = io.Copy(&stdoutBuf, stdoutPipe)
	}()

	go func() {
		defer wg.Done()
		_, _ = io.Copy(&stderrBuf, stderrPipe)
	}()

	if err := session.Start(cmd); err != nil {
		return "", "", fmt.Errorf("start cmd: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- session.Wait()
	}()

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGKILL) // 尽力 kill
		return "", "", ctx.Err()
	case err := <-done:
		wg.Wait()
		return stdoutBuf.String(), stderrBuf.String(), err
	}
}
