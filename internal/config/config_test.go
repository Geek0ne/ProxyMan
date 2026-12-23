package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func TestLoadConfigRespectsViperWorkDir(t *testing.T) {
	viper.Reset()
	defer viper.Reset()

	customDir := filepath.Join(t.TempDir(), "custom-work")
	viper.Set("workdir", customDir)
	viper.Set("loglevel", "debug")

	cfg := LoadConfig()
	if cfg.WorkDir != customDir {
		t.Errorf("WorkDir=%q, want %q", cfg.WorkDir, customDir)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("LogLevel=%q, want debug", cfg.LogLevel)
	}
	if _, err := os.Stat(customDir); err != nil {
		t.Errorf("expected custom workdir to be created: %v", err)
	}
}

func TestSystemProxyEnableDisableAndPort(t *testing.T) {
	dir := t.TempDir()
	sp := NewSystemProxy(&Config{WorkDir: dir})

	if err := sp.EnableWithPort(10809); err != nil {
		t.Fatalf("EnableWithPort failed: %v", err)
	}
	enabled, err := sp.Status()
	if err != nil || !enabled {
		t.Fatalf("expected enabled=true, got (%v, %v)", enabled, err)
	}
	data, _ := os.ReadFile(sp.EnvFile())
	if !strings.Contains(string(data), "127.0.0.1:10809") {
		t.Errorf("expected port 10809 in env file:\n%s", string(data))
	}

	if err := sp.Disable(); err != nil {
		t.Fatalf("Disable failed: %v", err)
	}
	enabled, _ = sp.Status()
	if enabled {
		t.Error("expected enabled=false after Disable")
	}
}

func TestFilterProxyEnvLines(t *testing.T) {
	in := "PATH=/usr/bin\nHTTP_PROXY=http://127.0.0.1:7890\nHTTPS_PROXY=http://127.0.0.1:7890\nNO_PROXY=localhost\nLANG=en_US.UTF-8\n"
	got := strings.Join(filterProxyEnvLines(in), "\n")
	if got != "PATH=/usr/bin\nLANG=en_US.UTF-8" {
		t.Errorf("unexpected filtered lines:\n%s", got)
	}
}
