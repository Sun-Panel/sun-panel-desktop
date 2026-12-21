package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Status struct {
	State string
	URL   string
	Error string
}

type Manager struct {
	DataDir   string
	BundleDir string

	mu     sync.Mutex
	status Status
	run    *process
	closed bool
}

type process struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	log      *os.File
	readyDir string
	done     chan struct{}
	stopping bool
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.run != nil {
		return nil
	}
	if err := m.start(); err != nil {
		m.status = Status{State: "failed", Error: err.Error()}
		return err
	}
	return nil
}

func (m *Manager) start() error {
	protocol, err := os.ReadFile(filepath.Join(m.BundleDir, "desktop-protocol"))
	if err != nil || strings.TrimSpace(string(protocol)) != "1" {
		return errors.New("Sun-Panel server bundle does not support the desktop protocol")
	}
	web := filepath.Join(m.BundleDir, "web")
	if _, err := os.Stat(filepath.Join(web, "index.html")); err != nil {
		return fmt.Errorf("Sun-Panel Web resources: %w", err)
	}
	name := "sun-panel"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	runtimeDir := filepath.Join(m.DataDir, "runtime")
	if err := os.MkdirAll(runtimeDir, 0700); err != nil {
		return err
	}
	readyDir, err := os.MkdirTemp(runtimeDir, "desktop-")
	if err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(runtimeDir, "desktop-server.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		_ = os.RemoveAll(readyDir)
		return err
	}
	readyFile := filepath.Join(readyDir, "listen")
	cmd := exec.Command(filepath.Join(m.BundleDir, name), "-config-path", filepath.Join(m.DataDir, "conf"))
	cmd.Dir = m.DataDir
	cmd.Env = append(cmd.Environ(), "SUN_PANEL_DESKTOP_READY="+readyFile, "SUN_PANEL_DESKTOP_WEB="+web)
	cmd.Stdout, cmd.Stderr = log, log
	configureCommand(cmd)
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		if stdin != nil {
			_ = stdin.Close()
		}
		_ = log.Close()
		_ = os.RemoveAll(readyDir)
		return err
	}
	run := &process{cmd: cmd, stdin: stdin, log: log, readyDir: readyDir, done: make(chan struct{})}
	m.run = run
	m.status = Status{State: "starting"}
	go m.wait(run)
	go m.awaitReady(run, readyFile)
	return nil
}

func (m *Manager) wait(run *process) {
	err := run.cmd.Wait()
	_ = run.log.Close()
	_ = os.RemoveAll(run.readyDir)
	m.mu.Lock()
	defer m.mu.Unlock()
	switch {
	case run.stopping && m.status.State != "failed":
		m.status = Status{State: "stopped"}
	case !run.stopping:
		message := "Sun-Panel exited unexpectedly"
		if err != nil {
			message += ": " + err.Error()
		}
		m.status = Status{State: "failed", Error: message + ". See runtime/desktop-server.log."}
	}
	m.run = nil
	close(run.done)
}

func (m *Manager) awaitReady(run *process, readyFile string) {
	timer := time.NewTimer(45 * time.Second)
	defer timer.Stop()
	ticker := time.NewTicker(125 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-run.done:
			return
		case <-timer.C:
			m.mu.Lock()
			if m.run != run || run.stopping {
				m.mu.Unlock()
				return
			}
			run.stopping = true
			m.status = Status{State: "failed", Error: "Sun-Panel did not become ready. See runtime/desktop-server.log."}
			m.mu.Unlock()
			stop(run)
			return
		case <-ticker.C:
			raw, err := os.ReadFile(readyFile)
			if err != nil {
				continue
			}
			address := strings.TrimSpace(string(raw))
			host, port, err := net.SplitHostPort(address)
			if err != nil || host != "127.0.0.1" {
				continue
			}
			if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
				continue
			}
			url := "http://" + address
			if !healthy(url) {
				continue
			}
			m.mu.Lock()
			if m.run == run && !run.stopping {
				m.status = Status{State: "running", URL: url}
			}
			m.mu.Unlock()
			return
		}
	}
}

func healthy(url string) bool {
	client := http.Client{
		Timeout:       500 * time.Millisecond,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Head(url + "/_sun_panel_desktop/ready")
	if err != nil {
		return false
	}
	_ = response.Body.Close()
	return response.StatusCode == http.StatusNoContent
}

func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.Stop()
}

func (m *Manager) Stop() {
	m.mu.Lock()
	run := m.run
	if run == nil {
		m.mu.Unlock()
		return
	}
	if run.stopping {
		m.mu.Unlock()
		<-run.done
		return
	}
	run.stopping = true
	m.status = Status{State: "stopping"}
	m.mu.Unlock()
	stop(run)
}

func stop(run *process) {
	_ = run.stdin.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	select {
	case <-run.done:
	case <-ctx.Done():
		if err := run.cmd.Process.Kill(); err == nil || errors.Is(err, os.ErrProcessDone) {
			<-run.done
		}
	}
}
