package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Geek0ne/ProxyMan/internal/config"
)

// EngineState represents the state of a proxy engine.
type EngineState struct {
	Engine  string `json:"engine"`
	State   string `json:"state"` // installed, running, not_installed
	Version string `json:"version,omitempty"`
	PID     int    `json:"pid,omitempty"`
}

// Manager manages proxy engines and their background processes.
type Manager struct {
	cfg   *Config
	mu    sync.RWMutex
	procs map[string]*exec.Cmd
}

// Config holds engine manager configuration.
type Config struct {
	WorkDir  string
	LogLevel string
}

// NewManager creates a new engine manager.
func NewManager(cfg *config.Config) *Manager {
	return &Manager{
		cfg: &Config{
			WorkDir:  cfg.WorkDir,
			LogLevel: cfg.LogLevel,
		},
		procs: make(map[string]*exec.Cmd),
	}
}

// NormalizeEngine maps engine aliases to their canonical directory name.
func NormalizeEngine(name string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "v2ray", "xray":
		return "v2ray", nil
	case "clash", "mihomo":
		return "clash", nil
	default:
		return "", fmt.Errorf("unsupported engine: %s (supported: v2ray/xray, clash/mihomo)", name)
	}
}

// BinaryName returns the executable filename for a canonical engine name.
func BinaryName(canonical string) string {
	switch canonical {
	case "v2ray":
		return "xray"
	case "clash":
		return "mihomo"
	default:
		return canonical
	}
}

// LogPath returns the default log file path for a canonical engine name.
func LogPath(workDir, canonical string) string {
	return filepath.Join(workDir, "logs", canonical+".log")
}

// PIDPath returns the PID file path for a canonical engine name.
func PIDPath(workDir, canonical string) string {
	return filepath.Join(workDir, "run", canonical+".pid")
}

func xrayArchiveName(goarch string) string {
	switch goarch {
	case "arm64":
		return "Xray-linux-arm64-v8a.zip"
	default:
		return "Xray-linux-64.zip"
	}
}

func matchMihomoAsset(goarch string) func(string) bool {
	prefix := "mihomo-linux-amd64-"
	if goarch == "arm64" {
		prefix = "mihomo-linux-arm64-"
	}
	return func(name string) bool {
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, prefix) || !strings.HasSuffix(lower, ".gz") {
			return false
		}
		for _, skip := range []string{"-compatible-", "-go1", "-v2-", "-v3-", "-alpha"} {
			if strings.Contains(lower, skip) {
				return false
			}
		}
		return true
	}
}

// XrayRelease defines the XTLS Xray-core GitHub release parameters.
var XrayRelease = EngineRelease{
	Name:        "Xray-core",
	BinaryName:  "xray",
	ArchiveName: xrayArchiveName(runtime.GOARCH),
	Owner:       "XTLS",
	Repo:        "Xray-core",
	IsZip:       true,
}

// MihomoRelease defines the MetaCubeX Mihomo (Clash Meta) release parameters.
var MihomoRelease = EngineRelease{
	Name:        "Mihomo (Clash Meta)",
	BinaryName:  "mihomo",
	ArchiveName: "mihomo-linux-" + runtime.GOARCH,
	MatchAsset:  matchMihomoAsset(runtime.GOARCH),
	Owner:       "MetaCubeX",
	Repo:        "mihomo",
	IsZip:       false,
	PostExtract: func(dir, binaryPath string) error {
		candidates := []string{
			binaryPath,
			filepath.Join(dir, "mihomo"),
			filepath.Join(dir, "clash"),
			filepath.Join(dir, "mihomo-linux-"+runtime.GOARCH),
		}
		for _, c := range candidates {
			if info, err := os.Stat(c); err == nil && !info.IsDir() {
				if c != binaryPath {
					if err := os.Rename(c, binaryPath); err != nil {
						return fmt.Errorf("rename %s to %s: %w", c, binaryPath, err)
					}
				}
				return nil
			}
		}
		return fmt.Errorf("mihomo binary not found after extraction")
	},
}

// Install installs a proxy engine.
func (m *Manager) Install(engine string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	canonical, err := NormalizeEngine(engine)
	if err != nil {
		return err
	}
	switch canonical {
	case "v2ray":
		return m.installXray()
	case "clash":
		return m.installMihomo()
	default:
		return fmt.Errorf("unsupported engine: %s", engine)
	}
}

// Uninstall removes a proxy engine and stops it if currently running.
func (m *Manager) Uninstall(engine string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	canonical, err := NormalizeEngine(engine)
	if err != nil {
		return err
	}

	_ = m.stopLocked(canonical)

	engineDir := filepath.Join(m.cfg.WorkDir, "engines", canonical)
	if _, err := os.Stat(engineDir); os.IsNotExist(err) {
		fmt.Printf("  %s is not installed\n", canonical)
		return nil
	}

	if err := os.RemoveAll(engineDir); err != nil {
		return fmt.Errorf("remove engine dir: %w", err)
	}
	_ = os.Remove(PIDPath(m.cfg.WorkDir, canonical))

	fmt.Printf("  ✓ %s uninstalled\n", canonical)
	return nil
}

// Start launches a proxy engine in the background, persisting its PID and redirecting output to a log file.
func (m *Manager) Start(engine, cfgFile string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	canonical, err := NormalizeEngine(engine)
	if err != nil {
		return err
	}

	engineDir := filepath.Join(m.cfg.WorkDir, "engines", canonical)
	if _, err := os.Stat(engineDir); os.IsNotExist(err) {
		return fmt.Errorf("%s is not installed. Run 'ProxyMan install %s' first", canonical, canonical)
	}

	binary := filepath.Join(engineDir, BinaryName(canonical))
	if _, err := os.Stat(binary); os.IsNotExist(err) {
		return fmt.Errorf("engine binary not found: %s", binary)
	}

	absCfg, err := filepath.Abs(cfgFile)
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	if _, err := os.Stat(absCfg); err != nil {
		return fmt.Errorf("config file not accessible: %w", err)
	}

	// Stop existing instance before starting a new one.
	_ = m.stopLocked(canonical)

	logFile := LogPath(m.cfg.WorkDir, canonical)
	if err := os.MkdirAll(filepath.Dir(logFile), 0o755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	lf, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}

	var cmdArgs []string
	switch canonical {
	case "v2ray":
		cmdArgs = []string{"run", "-config", absCfg}
	case "clash":
		cmdArgs = []string{"-d", engineDir, "-f", absCfg}
	}

	cmd := exec.Command(binary, cmdArgs...)
	cmd.Dir = engineDir
	cmd.Stdout = lf
	cmd.Stderr = lf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		lf.Close()
		return fmt.Errorf("start engine: %w", err)
	}
	lf.Close()

	pidPath := PIDPath(m.cfg.WorkDir, canonical)
	if err := os.MkdirAll(filepath.Dir(pidPath), 0o755); err != nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("create pid dir: %w", err)
	}
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(cmd.Process.Pid)+"\n"), 0o644); err != nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("write pid file: %w", err)
	}

	m.procs[canonical] = cmd
	fmt.Printf("  ✓ %s started (PID: %d)\n", canonical, cmd.Process.Pid)
	fmt.Printf("  Log: %s\n", logFile)
	return nil
}

// Stop stops a running proxy engine cleanly via SIGTERM, falling back to SIGKILL.
func (m *Manager) Stop(engine string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	canonical, err := NormalizeEngine(engine)
	if err != nil {
		return err
	}
	return m.stopLocked(canonical)
}

func (m *Manager) stopLocked(canonical string) error {
	pidPath := PIDPath(m.cfg.WorkDir, canonical)
	cmd, hasCmd := m.procs[canonical]

	pid := 0
	if hasCmd && cmd.Process != nil {
		pid = cmd.Process.Pid
	} else if p, err := readPIDFile(pidPath); err == nil {
		pid = p
	}

	if pid <= 0 || !isProcessAlive(pid) {
		delete(m.procs, canonical)
		_ = os.Remove(pidPath)
		fmt.Printf("  %s is not running\n", canonical)
		return nil
	}

	proc, err := os.FindProcess(pid)
	if err == nil {
		_ = proc.Signal(syscall.SIGTERM)
	}

	var waitDone chan struct{}
	if hasCmd {
		waitDone = make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(waitDone)
		}()
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if waitDone != nil {
			select {
			case <-waitDone:
				delete(m.procs, canonical)
				_ = os.Remove(pidPath)
				fmt.Printf("  ✓ %s stopped\n", canonical)
				return nil
			case <-time.After(50 * time.Millisecond):
			}
		} else {
			if !isProcessAlive(pid) {
				delete(m.procs, canonical)
				_ = os.Remove(pidPath)
				fmt.Printf("  ✓ %s stopped\n", canonical)
				return nil
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	// Force kill if still alive after graceful timeout.
	if proc != nil {
		if err := proc.Signal(syscall.SIGKILL); err != nil && isProcessAlive(pid) {
			return fmt.Errorf("kill process %d: %w", pid, err)
		}
	}
	if waitDone != nil {
		select {
		case <-waitDone:
		case <-time.After(1 * time.Second):
		}
	}

	delete(m.procs, canonical)
	_ = os.Remove(pidPath)
	fmt.Printf("  ✓ %s stopped\n", canonical)
	return nil
}

// Status returns the status of all engines.
func (m *Manager) Status() ([]EngineState, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var statuses []EngineState

	for _, canonical := range []string{"v2ray", "clash"} {
		engineDir := filepath.Join(m.cfg.WorkDir, "engines", canonical)
		state := EngineState{Engine: canonical}

		if _, err := os.Stat(engineDir); os.IsNotExist(err) {
			state.State = "not_installed"
		} else {
			state.State = "installed"
			versionFile := filepath.Join(engineDir, "version")
			if data, err := os.ReadFile(versionFile); err == nil {
				lines := strings.SplitN(string(data), "\n", 2)
				if len(lines) > 0 {
					state.Version = strings.TrimSpace(lines[0])
				}
			}

			pid := 0
			if cmd, ok := m.procs[canonical]; ok && cmd.Process != nil {
				pid = cmd.Process.Pid
			} else if p, err := readPIDFile(PIDPath(m.cfg.WorkDir, canonical)); err == nil {
				pid = p
			}

			if pid > 0 && isProcessAlive(pid) {
				state.State = "running"
				state.PID = pid
			} else if pid > 0 {
				// Clean stale PID file.
				_ = os.Remove(PIDPath(m.cfg.WorkDir, canonical))
			}
		}

		statuses = append(statuses, state)
	}

	return statuses, nil
}

// TestConfig validates an engine configuration using the engine's built-in check flag.
func (m *Manager) TestConfig(engine, cfgFile string) error {
	canonical, err := NormalizeEngine(engine)
	if err != nil {
		return err
	}

	engineDir := filepath.Join(m.cfg.WorkDir, "engines", canonical)
	binary := filepath.Join(engineDir, BinaryName(canonical))
	if _, err := os.Stat(binary); os.IsNotExist(err) {
		return fmt.Errorf("engine binary not found: %s", binary)
	}

	absCfg, err := filepath.Abs(cfgFile)
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	if _, err := os.Stat(absCfg); err != nil {
		return fmt.Errorf("config file not found: %s", absCfg)
	}

	var args []string
	switch canonical {
	case "v2ray":
		args = []string{"run", "-test", "-config", absCfg}
	case "clash":
		args = []string{"-t", "-d", engineDir, "-f", absCfg}
	}

	cmd := exec.Command(binary, args...)
	cmd.Dir = engineDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("config validation failed: %w\n%s", err, msg)
		}
		return fmt.Errorf("config validation failed: %w", err)
	}
	return nil
}

func readPIDFile(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("invalid pid in %s", path)
	}
	return pid, nil
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && err != syscall.EPERM {
		return false
	}
	// On Linux, ignore zombie processes so status/stop don't report exited children as running.
	if data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
		stat := string(data)
		if idx := strings.LastIndexByte(stat, ')'); idx >= 0 && idx+2 < len(stat) {
			if stat[idx+2] == 'Z' {
				return false
			}
		}
	}
	return true
}

func (m *Manager) installXray() error {
	engineDir := filepath.Join(m.cfg.WorkDir, "engines", "v2ray")

	fmt.Println("Installing Xray-core (XTLS)...")
	fmt.Println("  Source: github.com/XTLS/Xray-core")

	binaryPath, hash, err := DownloadEngine(XrayRelease, engineDir)
	if err != nil {
		return fmt.Errorf("download xray: %w", err)
	}

	fmt.Printf("  ✓ Binary installed: %s\n", binaryPath)
	fmt.Printf("  ✓ SHA256: %s\n", hash)

	configPath, err := WriteXrayConfig(engineDir, m.cfg.LogLevel, "vmess", nil)
	if err != nil {
		return fmt.Errorf("generate xray config: %w", err)
	}
	fmt.Printf("  ✓ Config: %s\n", configPath)

	servicePath, err := WriteSystemdService(engineDir, "xray", "config.json", "Xray-core proxy engine")
	if err != nil {
		return fmt.Errorf("generate service: %w", err)
	}
	fmt.Printf("  ✓ Systemd service: %s\n", servicePath)

	return nil
}

func (m *Manager) installMihomo() error {
	engineDir := filepath.Join(m.cfg.WorkDir, "engines", "clash")

	fmt.Println("Installing Mihomo (Clash Meta)...")
	fmt.Println("  Source: github.com/MetaCubeX/mihomo")

	binaryPath, hash, err := DownloadEngine(MihomoRelease, engineDir)
	if err != nil {
		return fmt.Errorf("download mihomo: %w", err)
	}

	fmt.Printf("  ✓ Binary installed: %s\n", binaryPath)
	fmt.Printf("  ✓ SHA256: %s\n", hash)

	configPath, err := WriteMihomoConfig(engineDir, m.cfg.LogLevel, "full")
	if err != nil {
		return fmt.Errorf("generate mihomo config: %w", err)
	}
	fmt.Printf("  ✓ Config: %s\n", configPath)

	servicePath, err := WriteSystemdService(engineDir, "mihomo", "config.yaml", "Mihomo (Clash Meta) proxy engine")
	if err != nil {
		return fmt.Errorf("generate service: %w", err)
	}
	fmt.Printf("  ✓ Systemd service: %s\n", servicePath)

	return nil
}

// GetConfigPath returns the config file path for an engine.
func (m *Manager) GetConfigPath(engine string) string {
	canonical, err := NormalizeEngine(engine)
	if err != nil {
		return ""
	}
	switch canonical {
	case "v2ray":
		return filepath.Join(m.cfg.WorkDir, "engines", "v2ray", "config.json")
	case "clash":
		return filepath.Join(m.cfg.WorkDir, "engines", "clash", "config.yaml")
	}
	return ""
}
