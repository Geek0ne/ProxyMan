package node

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestStoreCorruptFilePreserved(t *testing.T) {
	dir := t.TempDir()
	nodeDir := filepath.Join(dir, "nodes")
	if err := os.MkdirAll(nodeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	storePath := filepath.Join(nodeDir, "nodes.json")
	if err := os.WriteFile(storePath, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}

	s := NewStore(dir)
	if s.LoadError() == nil {
		t.Fatal("expected LoadError on corrupted nodes.json")
	}

	entries, _ := os.ReadDir(nodeDir)
	foundBackup := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "nodes.json.corrupt.") {
			foundBackup = true
		}
	}
	if !foundBackup {
		t.Error("expected corrupt backup file to be preserved")
	}
}

func TestTrimUTF8Safe(t *testing.T) {
	s := "香港高速节点专线一二三四五六七"
	got := trim(s, 6)
	if len([]rune(got)) != 6 {
		t.Errorf("expected 6 runes, got %d (%q)", len([]rune(got)), got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("expected ellipsis suffix, got %q", got)
	}
}

func TestRenderXrayPicksFastestAndSkipsUnsupported(t *testing.T) {
	nodes := []*Node{
		{Name: "Slow", Type: "vless", Server: "slow.example.com", Port: 443, UUID: "u1", Security: "reality", PublicKey: "pk", SNI: "cf.com", LastDelay: 250},
		{Name: "Fast", Type: "trojan", Server: "fast.example.com", Port: 443, Password: "pw", TLS: true, LastDelay: 40},
		{Name: "HY2Only", Type: "hysteria2", Server: "hy.example.com", Port: 443, Password: "pw", TLS: true},
	}

	gen := NewGenerator(t.TempDir(), "info", SplitChina)
	_, content, err := gen.RenderXray(nodes)
	if err != nil {
		t.Fatalf("RenderXray failed: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}

	outbounds := parsed["outbounds"].([]any)
	// Expected: Fast, Slow, direct, block (HY2Only skipped).
	if len(outbounds) != 4 {
		t.Fatalf("expected 4 outbounds, got %d", len(outbounds))
	}
	first := outbounds[0].(map[string]any)
	if first["tag"] != "proxy-fast" {
		t.Errorf("expected fastest node first, got %v", first["tag"])
	}

	// Verify realitySettings rendered on Slow outbound.
	second := outbounds[1].(map[string]any)
	stream := second["streamSettings"].(map[string]any)
	if stream["security"] != "reality" {
		t.Errorf("expected reality security, got %v", stream["security"])
	}
}

func TestRenderXrayAllUnsupportedReturnsError(t *testing.T) {
	nodes := []*Node{
		{Name: "HY2", Type: "hysteria2", Server: "hy.example.com", Port: 443, Password: "pw"},
	}
	gen := NewGenerator(t.TempDir(), "info", SplitFull)
	if _, _, err := gen.RenderXray(nodes); err == nil {
		t.Fatal("expected error when no node is Xray-compatible")
	}
}

func TestRenderClashSingleAutoGroup(t *testing.T) {
	nodes := []*Node{
		{Name: "NodeA", Type: "vless", Server: "a.example.com", Port: 443, UUID: "u1", Security: "reality", PublicKey: "pk", SNI: "cf.com", Fingerprint: "chrome"},
		{Name: "NodeB", Type: "hysteria2", Server: "b.example.com", Port: 443, Password: "pw", TLS: true, SkipCertVerify: true},
	}

	gen := NewGenerator(t.TempDir(), "info", SplitChina)
	_, content, err := gen.RenderClash(nodes)
	if err != nil {
		t.Fatalf("RenderClash failed: %v", err)
	}

	var parsed map[string]any
	if err := yaml.Unmarshal([]byte(content), &parsed); err != nil {
		t.Fatalf("invalid yaml: %v", err)
	}

	groups := parsed["proxy-groups"].([]any)
	if len(groups) != 2 {
		t.Fatalf("expected 2 proxy-groups (Auto + ProxyMan), got %d", len(groups))
	}
	autoGroup := groups[0].(map[string]any)
	if autoGroup["name"] != "Auto" || autoGroup["type"] != "url-test" {
		t.Errorf("unexpected auto group: %+v", autoGroup)
	}
	selectGroup := groups[1].(map[string]any)
	members := selectGroup["proxies"].([]any)
	if len(members) != 4 || members[0] != "Auto" {
		t.Errorf("expected select group to reference Auto first, got %+v", members)
	}

	proxies := parsed["proxies"].([]any)
	p0 := proxies[0].(map[string]any)
	if p0["servername"] != "cf.com" || p0["client-fingerprint"] != "chrome" {
		t.Errorf("expected vless servername and fingerprint, got %+v", p0)
	}
}
