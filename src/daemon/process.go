// Package daemon manages Bonafile and Kubo background processes.
package daemon

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const processEnv = "BONAFILE_MANAGED_PROCESS"

type Manager struct {
	directory string
}

func New() (*Manager, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("locate Bonafile configuration directory: %w", err)
	}
	directory := filepath.Join(base, "bonafile", "processes")
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, fmt.Errorf("create Bonafile process directory: %w", err)
	}
	return &Manager{directory: directory}, nil
}

func (m *Manager) Start(name, executable string, args []string) (int, error) {
	if !validName(name) {
		return 0, errors.New("invalid managed process name")
	}
	if pid, running, err := m.Status(name); err != nil {
		return 0, err
	} else if running {
		return pid, fmt.Errorf("%s is already running (PID %d)", name, pid)
	}
	if err := os.MkdirAll(m.directory, 0700); err != nil {
		return 0, err
	}
	log, err := os.OpenFile(m.logPath(name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return 0, fmt.Errorf("open %s log: %w", name, err)
	}
	defer log.Close()

	command := exec.Command(executable, args...)
	command.Stdin = nil
	command.Stdout = log
	command.Stderr = log
	command.Env = withManagedProcess(os.Environ(), name)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return 0, fmt.Errorf("start %s: %w", name, err)
	}
	pid := command.Process.Pid
	if err := command.Process.Release(); err != nil {
		_ = syscall.Kill(pid, syscall.SIGTERM)
		return 0, fmt.Errorf("detach %s process: %w", name, err)
	}
	if err := os.WriteFile(m.pidPath(name), []byte(strconv.Itoa(pid)+"\n"), 0600); err != nil {
		_ = syscall.Kill(pid, syscall.SIGTERM)
		return 0, fmt.Errorf("save %s PID: %w", name, err)
	}
	return pid, nil
}

func (m *Manager) Status(name string) (int, bool, error) {
	if !validName(name) {
		return 0, false, errors.New("invalid managed process name")
	}
	data, err := os.ReadFile(m.pidPath(name))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid < 2 {
		_ = os.Remove(m.pidPath(name))
		return 0, false, nil
	}
	if !isManaged(pid, name) {
		_ = os.Remove(m.pidPath(name))
		return 0, false, nil
	}
	return pid, true, nil
}

func (m *Manager) Stop(name string) (bool, error) {
	pid, running, err := m.Status(name)
	if err != nil || !running {
		return false, err
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return false, fmt.Errorf("stop %s (PID %d): %w", name, pid, err)
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if !isManaged(pid, name) {
			m.removePID(name, pid)
			return true, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false, fmt.Errorf("%s (PID %d) did not stop; see %s", name, pid, m.logPath(name))
}

func (m *Manager) LogPath(name string) string { return m.logPath(name) }

func (m *Manager) RemoveIfSelf(name string) {
	if os.Getenv(processEnv) != name {
		return
	}
	m.removePID(name, os.Getpid())
}

func (m *Manager) removePID(name string, pid int) {
	data, err := os.ReadFile(m.pidPath(name))
	if err == nil && strings.TrimSpace(string(data)) == strconv.Itoa(pid) {
		_ = os.Remove(m.pidPath(name))
	}
}

func (m *Manager) pidPath(name string) string { return filepath.Join(m.directory, name+".pid") }
func (m *Manager) logPath(name string) string { return filepath.Join(m.directory, name+".log") }

func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

func withManagedProcess(environment []string, name string) []string {
	result := make([]string, 0, len(environment)+1)
	for _, item := range environment {
		if !strings.HasPrefix(item, processEnv+"=") {
			result = append(result, item)
		}
	}
	return append(result, processEnv+"="+name)
}

// PID-file processes are only controlled when their inherited marker matches.
func isManaged(pid int, name string) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return false
	}
	environment, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		return false
	}
	return strings.Contains(string(environment), processEnv+"="+name+"\x00")
}
