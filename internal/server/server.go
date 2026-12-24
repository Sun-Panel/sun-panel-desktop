package server

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hslr-s/sun-panel-desktop/internal/config"
)

type Status struct {
	ListenAddress string
	State         string
	URL           string
	Error         string
}

type Manager struct {
	DataDir   string
	BundleDir string

	lifecycle sync.Mutex
	mu        sync.Mutex
	status    Status
	run       *process
	closed    bool

	// First-run admin credentials live in memory only, are injected into the
	// backend on start, and are cleared once the service becomes ready.
	adminUsername string
	adminPassword string
}

// SetInitialAdmin stores first-run credentials in memory so the next backend
// start can create the administrator account via environment variables.
func (m *Manager) SetInitialAdmin(username, password string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adminUsername, m.adminPassword = username, password
}

type process struct {
	cmd      *exec.Cmd
	log      *os.File
	done     chan struct{}
	stopping bool
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) Start() error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	return m.startLocked()
}

func (m *Manager) SaveSettings(values map[config.Key]string) error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.closed {
		return errors.New("Sun-Panel Desktop is closing")
	}
	file, err := config.LoadServer(m.DataDir)
	if err != nil {
		return err
	}
	base := file.Section("base")
	oldHost, oldPort := base.Key("http_address").String(), base.Key("http_port").String()
	for key, value := range values {
		file.Section(key.Section).Key(key.Name).SetValue(value)
	}
	// Check before committing the new endpoint or stopping the working service.
	// The old service may still own the port, so defer conflicts to start().
	host, port := base.Key("http_address").String(), base.Key("http_port").String()
	if host != oldHost || port != oldPort {
		if _, err := config.Port(port); err != nil {
			return err
		}
		listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
		if err == nil {
			_ = listener.Close()
		} else if !addressInUse(err) {
			if runtime.GOOS == "linux" && errors.Is(err, syscall.EACCES) {
				if config.Language(m.DataDir) == "zh" {
					return fmt.Errorf("没有权限监听端口 %s，请尝试 3002。配置未保存。", port)
				}
				return fmt.Errorf("permission denied on port %s. Try 3002. Settings were not saved.", port)
			}
			return fmt.Errorf("cannot use configured HTTP address: %w", err)
		}
	}
	if err := config.SaveServer(m.DataDir, file); err != nil {
		return err
	}
	if err := m.stopLocked(); err != nil {
		return err
	}
	return m.startLocked()
}

func addressInUse(err error) bool {
	return errors.Is(err, syscall.EADDRINUSE) || (runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(10048)))
}

func (m *Manager) startLocked() error {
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
	web := filepath.Join(m.BundleDir, "web")
	if _, err := os.Stat(filepath.Join(web, "index.html")); err != nil {
		return fmt.Errorf("Sun-Panel Web resources: %w", err)
	}
	file, err := config.LoadServer(m.DataDir)
	if err != nil {
		return err
	}
	base := file.Section("base")
	host := base.Key("http_address").MustString("0.0.0.0")
	port, err := config.Port(base.Key("http_port").String())
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if addressInUse(err) {
		listener, err = net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err == nil {
			port = strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
			base.Key("http_port").SetValue(port)
		}
	}
	if err != nil {
		return fmt.Errorf("cannot use configured HTTP address: %w", err)
	}
	_ = listener.Close()
	listenAddress := net.JoinHostPort(host, port)
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	} else if host == "::" {
		host = "::1"
	}
	url := "http://" + net.JoinHostPort(host, port)
	base.Key("web_path").SetValue(filepath.ToSlash(web))
	if err := config.SaveServer(m.DataDir, file); err != nil {
		return err
	}
	name := "sun-panel"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	runtimeDir := filepath.Join(m.DataDir, "runtime")
	if err := os.MkdirAll(runtimeDir, 0700); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(runtimeDir, "desktop-server.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(m.BundleDir, name))
	cmd.Dir = m.DataDir
	cmd.Stdout, cmd.Stderr = log, log
	cmd.Env = adminEnvironment(m.adminUsername, m.adminPassword)
	configureCommand(cmd)
	if err := cmd.Start(); err != nil {
		_ = log.Close()
		return err
	}
	run := &process{cmd: cmd, log: log, done: make(chan struct{})}
	m.run = run
	m.status = Status{State: "starting"}
	go m.wait(run)
	go m.awaitReady(run, listenAddress, url)
	return nil
}

// adminEnvironment injects the first-run administrator credentials into the
// backend process, overriding any values inherited from the parent environment.
func adminEnvironment(username, password string) []string {
	env := os.Environ()
	if username == "" || password == "" {
		return env
	}
	filtered := make([]string, 0, len(env)+2)
	for _, entry := range env {
		if strings.HasPrefix(entry, "SUN_PANEL_ADMIN_USERNAME=") || strings.HasPrefix(entry, "SUN_PANEL_ADMIN_PASSWORD=") {
			continue
		}
		filtered = append(filtered, entry)
	}
	return append(filtered,
		"SUN_PANEL_ADMIN_USERNAME="+username,
		"SUN_PANEL_ADMIN_PASSWORD="+password,
	)
}

func (m *Manager) wait(run *process) {
	err := run.cmd.Wait()
	_ = run.log.Close()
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

func (m *Manager) awaitReady(run *process, listenAddress, url string) {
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
			_ = m.terminate(run)
			return
		case <-ticker.C:
			if !healthy(url) {
				continue
			}
			m.mu.Lock()
			if m.run == run && !run.stopping {
				m.status = Status{State: "running", ListenAddress: listenAddress, URL: url}
				// The backend creates the initial account before serving HTTP,
				// so mark setup done and drop credentials only once ready.
				markDone := m.adminUsername != "" && m.adminPassword != ""
				m.adminUsername, m.adminPassword = "", ""
				if markDone {
					if err := config.MarkAdminSetupDone(m.DataDir); err != nil {
						log.Printf("mark admin setup done: %v", err)
					}
				}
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
	request, err := http.NewRequest(http.MethodGet, url+"/", nil)
	if err != nil {
		return false
	}
	request.Header.Set("Accept", "text/html")
	response, err := client.Do(request)
	if err != nil {
		return false
	}
	_ = response.Body.Close()
	return response.StatusCode == http.StatusOK && strings.Contains(response.Header.Get("Content-Type"), "text/html")
}

func (m *Manager) Close() {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	m.closed = true
	_ = m.stopLocked()
}

func (m *Manager) Stop() error {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	return m.stopLocked()
}

func (m *Manager) stopLocked() error {
	m.mu.Lock()
	run := m.run
	if run == nil {
		m.mu.Unlock()
		return nil
	}
	if !run.stopping {
		run.stopping = true
		m.status = Status{State: "stopping"}
	}
	m.mu.Unlock()
	return m.terminate(run)
}

func (m *Manager) terminate(run *process) error {
	if err := run.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		m.mu.Lock()
		if m.run == run {
			run.stopping = false
			m.status = Status{State: "failed", Error: err.Error()}
		}
		m.mu.Unlock()
		return err
	}
	<-run.done
	return nil
}
