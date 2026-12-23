package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	defaultClashPort = 7890
	defaultXrayPort  = 10809
)

// SystemProxy manages system-wide proxy settings.
type SystemProxy struct {
	cfg *Config
}

// Enable enables system-wide proxy using the detected active engine port.
func (sp *SystemProxy) Enable() error {
	return sp.EnableWithPort(sp.DetectPort())
}

// EnableWithPort writes proxy environment settings for the given local HTTP proxy port.
func (sp *SystemProxy) EnableWithPort(port int) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("invalid proxy port: %d", port)
	}
	if err := os.MkdirAll(sp.cfg.WorkDir, 0o755); err != nil {
		return fmt.Errorf("create work dir: %w", err)
	}

	envFile := filepath.Join(sp.cfg.WorkDir, "proxy-env")
	proxyURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	content := fmt.Sprintf(`export HTTP_PROXY=%s
export HTTPS_PROXY=%s
export http_proxy=%s
export https_proxy=%s
export NO_PROXY=localhost,127.0.0.1
export no_proxy=localhost,127.0.0.1
`, proxyURL, proxyURL, proxyURL, proxyURL)

	if err := os.WriteFile(envFile, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write env file: %w", err)
	}

	if os.Geteuid() == 0 {
		if err := sp.updateEtcEnvironment(proxyURL); err != nil {
			return fmt.Errorf("update /etc/environment: %w", err)
		}
	}

	return nil
}

// Disable disables system-wide proxy settings.
func (sp *SystemProxy) Disable() error {
	envFile := filepath.Join(sp.cfg.WorkDir, "proxy-env")
	if err := os.Remove(envFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove env file: %w", err)
	}
	if os.Geteuid() == 0 {
		if err := sp.removeEtcEnvironment(); err != nil {
			return fmt.Errorf("clean /etc/environment: %w", err)
		}
	}
	return nil
}

// Status returns whether system proxy is enabled.
func (sp *SystemProxy) Status() (bool, error) {
	envFile := filepath.Join(sp.cfg.WorkDir, "proxy-env")
	_, err := os.Stat(envFile)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// EnvFile returns the path to the generated proxy environment file.
func (sp *SystemProxy) EnvFile() string {
	return filepath.Join(sp.cfg.WorkDir, "proxy-env")
}

// DetectPort picks the local HTTP proxy port based on whichever engine appears active.
func (sp *SystemProxy) DetectPort() int {
	if sp.isEnginePIDRunning("clash") {
		return defaultClashPort
	}
	if sp.isEnginePIDRunning("v2ray") {
		return defaultXrayPort
	}
	// Fallback to installed engine if only Xray is installed.
	clashDir := filepath.Join(sp.cfg.WorkDir, "engines", "clash")
	v2rayDir := filepath.Join(sp.cfg.WorkDir, "engines", "v2ray")
	_, clashErr := os.Stat(clashDir)
	_, v2rayErr := os.Stat(v2rayDir)
	if os.IsNotExist(clashErr) && v2rayErr == nil {
		return defaultXrayPort
	}
	return defaultClashPort
}

func (sp *SystemProxy) isEnginePIDRunning(canonical string) bool {
	data, err := os.ReadFile(filepath.Join(sp.cfg.WorkDir, "run", canonical+".pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return false
	}
	err = syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func filterProxyEnvLines(content string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		upper := strings.ToUpper(trimmed)
		if strings.HasPrefix(upper, "HTTP_PROXY=") ||
			strings.HasPrefix(upper, "HTTPS_PROXY=") ||
			strings.HasPrefix(upper, "NO_PROXY=") {
			continue
		}
		if trimmed == "" && len(out) > 0 && out[len(out)-1] == "" {
			continue
		}
		out = append(out, line)
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return out
}

func (sp *SystemProxy) updateEtcEnvironment(proxyURL string) error {
	data, err := os.ReadFile("/etc/environment")
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := filterProxyEnvLines(string(data))
	lines = append(lines,
		"HTTP_PROXY="+proxyURL,
		"HTTPS_PROXY="+proxyURL,
		"NO_PROXY=localhost,127.0.0.1",
	)
	return os.WriteFile("/etc/environment", []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func (sp *SystemProxy) removeEtcEnvironment() error {
	data, err := os.ReadFile("/etc/environment")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	lines := filterProxyEnvLines(string(data))
	content := ""
	if len(lines) > 0 {
		content = strings.Join(lines, "\n") + "\n"
	}
	return os.WriteFile("/etc/environment", []byte(content), 0o644)
}
