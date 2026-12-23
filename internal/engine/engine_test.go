package engine

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Geek0ne/ProxyMan/internal/config"
)

func TestWriteXrayConfig(t *testing.T) {
	dir := t.TempDir()
	configPath, err := WriteXrayConfig(dir, "warning", "vmess", nil)
	if err != nil {
		t.Fatalf("WriteXrayConfig failed: %v", err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}

	content := string(data)
	for _, want := range []string{"10809", "10808", "vmess", "warning"} {
		if !strings.Contains(content, want) {
			t.Errorf("config missing %q", want)
		}
	}
}

func TestWriteMihomoConfig(t *testing.T) {
	dir := t.TempDir()
	configPath, err := WriteMihomoConfig(dir, "info", "full")
	if err != nil {
		t.Fatalf("WriteMihomoConfig failed: %v", err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}

	content := string(data)
	for _, want := range []string{"7890", "Proxy", "url-test", "fake-ip"} {
		if !strings.Contains(content, want) {
			t.Errorf("config missing %q", want)
		}
	}
}

func TestWriteSystemdService(t *testing.T) {
	dir := t.TempDir()
	xraySvc, err := WriteSystemdService(dir, "xray", "config.json", "Test Xray Service")
	if err != nil {
		t.Fatalf("WriteSystemdService xray failed: %v", err)
	}
	xrayData, _ := os.ReadFile(xraySvc)
	xrayContent := string(xrayData)
	for _, want := range []string{"Test Xray Service", "run -config", "Restart=on-failure", "[Install]"} {
		if !strings.Contains(xrayContent, want) {
			t.Errorf("xray service missing %q:\n%s", want, xrayContent)
		}
	}

	mihomoSvc, err := WriteSystemdService(dir, "mihomo", "config.yaml", "Test Mihomo Service")
	if err != nil {
		t.Fatalf("WriteSystemdService mihomo failed: %v", err)
	}
	mihomoData, _ := os.ReadFile(mihomoSvc)
	mihomoContent := string(mihomoData)
	if !strings.Contains(mihomoContent, "-d "+dir+" -f "+filepath.Join(dir, "config.yaml")) {
		t.Errorf("mihomo service missing -d/-f flags:\n%s", mihomoContent)
	}
	if strings.Contains(mihomoContent, "run -config") {
		t.Errorf("mihomo service must not use xray 'run -config' flags:\n%s", mihomoContent)
	}
}

func TestWriteTProxyService(t *testing.T) {
	dir := t.TempDir()
	svc, err := WriteTProxyService(dir, "mihomo", "config.yaml")
	if err != nil {
		t.Fatalf("WriteTProxyService failed: %v", err)
	}
	data, _ := os.ReadFile(svc)
	want := "ExecStart=" + filepath.Join(dir, "mihomo") + " -d " + dir + " -f " + filepath.Join(dir, "config.yaml")
	if !strings.Contains(string(data), want) {
		t.Errorf("expected %q in tproxy service:\n%s", want, string(data))
	}
}

func TestNormalizeEngine(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"v2ray", "v2ray", false},
		{"xray", "v2ray", false},
		{"XRAY", "v2ray", false},
		{"clash", "clash", false},
		{"mihomo", "clash", false},
		{"Mihomo", "clash", false},
		{"unknown", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeEngine(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("NormalizeEngine(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("NormalizeEngine(%q)=%q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEngineReleaseNames(t *testing.T) {
	if XrayRelease.Owner != "XTLS" {
		t.Errorf("XrayRelease.Owner = %q, want XTLS", XrayRelease.Owner)
	}
	if MihomoRelease.Owner != "MetaCubeX" {
		t.Errorf("MihomoRelease.Owner = %q, want MetaCubeX", MihomoRelease.Owner)
	}
}

func TestMatchMihomoAsset(t *testing.T) {
	match := matchMihomoAsset("amd64")
	if !match("mihomo-linux-amd64-v1.19.0.gz") {
		t.Error("expected primary amd64 gz asset to match")
	}
	if match("mihomo-linux-amd64-compatible-v1.19.0.gz") {
		t.Error("did not expect compatible variant to match")
	}
	if match("mihomo-linux-amd64-v3-v1.19.0.gz") {
		t.Error("did not expect v3 variant to match")
	}
	if match("mihomo-linux-arm64-v1.19.0.gz") {
		t.Error("did not expect arm64 asset to match")
	}
	if !match("mihomo-linux-amd64-v2.0.0.gz") {
		t.Error("expected v2.0.0 release tag not to be excluded as a CPU variant")
	}
}

func TestResolveReleaseAndChecksum(t *testing.T) {
	payload := []byte("fake-binary-bytes")
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/XTLS/Xray-core/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"tag_name": "v25.1.1",
				"assets": [
					{"name": "Xray-linux-64.zip.dgst", "browser_download_url": "http://` + r.Host + `/xray.dgst"},
					{"name": "Xray-linux-64.zip", "browser_download_url": "http://` + r.Host + `/xray.zip", "digest": "sha256:` + hexSum + `"}
				]
			}`))
		case "/xray.dgst":
			_, _ = w.Write([]byte("SHA2-256= " + hexSum + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	asset, checksumAsset, tag, err := resolveRelease(srv.Client(), EngineRelease{
		Owner:       "XTLS",
		Repo:        "Xray-core",
		ArchiveName: "Xray-linux-64.zip",
	}, srv.URL)
	if err != nil {
		t.Fatalf("resolveRelease failed: %v", err)
	}
	if tag != "v25.1.1" {
		t.Errorf("tag=%q, want v25.1.1", tag)
	}
	if asset.Name != "Xray-linux-64.zip" {
		t.Errorf("asset=%q, want Xray-linux-64.zip", asset.Name)
	}
	if checksumAsset == nil || checksumAsset.Name != "Xray-linux-64.zip.dgst" {
		t.Fatalf("unexpected checksum asset: %+v", checksumAsset)
	}

	if err := verifyChecksum(srv.Client(), asset, checksumAsset, hexSum); err != nil {
		t.Errorf("expected valid digest to pass: %v", err)
	}
	if err := verifyChecksum(srv.Client(), asset, checksumAsset, strings.Repeat("0", 64)); err == nil {
		t.Error("expected mismatched digest to fail")
	}

	// Fallback to .dgst file when digest field is absent.
	assetNoDigest := *asset
	assetNoDigest.Digest = ""
	if err := verifyChecksum(srv.Client(), &assetNoDigest, checksumAsset, hexSum); err != nil {
		t.Errorf("expected valid dgst verification to pass: %v", err)
	}
	if err := verifyChecksum(srv.Client(), &assetNoDigest, checksumAsset, strings.Repeat("0", 64)); err == nil {
		t.Error("expected mismatched dgst verification to fail")
	}
}

func TestParseExpectedSHA256(t *testing.T) {
	h := strings.Repeat("a", 64)
	if got, ok := parseExpectedSHA256("MD5= 1234\nSHA2-256= "+h+"\n", "Xray-linux-64.zip"); !ok || got != h {
		t.Errorf("dgst parse got=(%q,%v), want (%q,true)", got, ok, h)
	}
	if got, ok := parseExpectedSHA256(h+"  mihomo-linux-amd64.gz\n", "mihomo-linux-amd64.gz"); !ok || got != h {
		t.Errorf("sha256sum parse got=(%q,%v), want (%q,true)", got, ok, h)
	}
	if _, ok := parseExpectedSHA256(h+"  other-file.gz\n", "mihomo-linux-amd64.gz"); ok {
		t.Error("should not match unrelated filename")
	}
}

func TestExtractGzip(t *testing.T) {
	dir := t.TempDir()
	gzPath := filepath.Join(dir, "bin.gz")
	f, err := os.Create(gzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	_, _ = gw.Write([]byte("hello-mihomo"))
	gw.Close()
	f.Close()

	out := filepath.Join(dir, "mihomo")
	if err := extractGzip(gzPath, out); err != nil {
		t.Fatalf("extractGzip failed: %v", err)
	}
	data, _ := os.ReadFile(out)
	if string(data) != "hello-mihomo" {
		t.Errorf("got %q, want hello-mihomo", string(data))
	}
}

func TestSafeJoinRejectsTraversal(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "engine")
	if _, err := safeJoin(dest, "../evil"); err == nil {
		t.Error("expected ../evil to be rejected")
	}
	if _, err := safeJoin(dest, "../engine-evil/bin"); err == nil {
		t.Error("expected prefix-collision traversal to be rejected")
	}
	if _, err := safeJoin(dest, "sub/file.dat"); err != nil {
		t.Errorf("expected valid nested entry to pass: %v", err)
	}
}

func TestExtractZipRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "evil.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../escape.txt")
	_, _ = w.Write([]byte("nope"))
	zw.Close()
	f.Close()

	if err := extractZip(zipPath, filepath.Join(dir, "dest")); err == nil {
		t.Error("expected zip slip archive to return an error")
	}
}

func TestExtractTarGzRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	tgzPath := filepath.Join(dir, "evil.tar.gz")
	f, err := os.Create(tgzPath)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	_ = tw.WriteHeader(&tar.Header{Name: "../escape.txt", Mode: 0o644, Size: 4, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("nope"))
	tw.Close()
	gw.Close()
	f.Close()

	if err := extractTarGz(tgzPath, filepath.Join(dir, "dest")); err == nil {
		t.Error("expected tar slip archive to return an error")
	}
}

func TestManagerLifecycleAcrossInstances(t *testing.T) {
	workDir := t.TempDir()
	engineDir := filepath.Join(workDir, "engines", "v2ray")
	if err := os.MkdirAll(engineDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Minimal fake engine script supporting -test and long-running mode with logging.
	script := `#!/bin/sh
if [ "$2" = "-test" ]; then
  if grep -q "INVALID" "$4"; then
    echo "bad config" >&2
    exit 1
  fi
  echo "Configuration OK."
  exit 0
fi
echo "engine started"
trap 'echo "engine stopping"; exit 0' TERM
sleep 30 &
wait $!
`
	binPath := filepath.Join(engineDir, "xray")
	if err := os.WriteFile(binPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(engineDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{WorkDir: workDir, LogLevel: "info"}
	m1 := NewManager(cfg)

	// Alias "xray" should normalize cleanly to "v2ray".
	if err := m1.TestConfig("xray", cfgPath); err != nil {
		t.Fatalf("TestConfig valid failed: %v", err)
	}
	badCfg := filepath.Join(engineDir, "bad.json")
	_ = os.WriteFile(badCfg, []byte("INVALID"), 0o644)
	if err := m1.TestConfig("xray", badCfg); err == nil {
		t.Error("expected TestConfig to fail on invalid config")
	}

	if err := m1.Start("xray", cfgPath); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Use a separate Manager instance to simulate a subsequent CLI invocation.
	m2 := NewManager(cfg)
	statuses, err := m2.Status()
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}
	var v2rayState EngineState
	for _, s := range statuses {
		if s.Engine == "v2ray" {
			v2rayState = s
		}
	}
	if v2rayState.State != "running" || v2rayState.PID <= 0 {
		t.Fatalf("expected v2ray running across instances, got %+v", v2rayState)
	}

	time.Sleep(100 * time.Millisecond)
	logBytes, err := os.ReadFile(LogPath(workDir, "v2ray"))
	if err != nil {
		t.Fatalf("expected log file to exist: %v", err)
	}
	if !strings.Contains(string(logBytes), "engine started") {
		t.Errorf("expected startup log line, got %q", string(logBytes))
	}

	if err := m2.Stop("xray"); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	statuses, _ = m2.Status()
	for _, s := range statuses {
		if s.Engine == "v2ray" && s.State == "running" {
			t.Errorf("expected v2ray stopped after Stop, got %+v", s)
		}
	}
}

func TestConfigFileNames(t *testing.T) {
	dir := t.TempDir()
	xrayPath, _ := WriteXrayConfig(dir, "info", "vmess", nil)
	if filepath.Base(xrayPath) != "config.json" {
		t.Errorf("Xray config name = %q, want config.json", filepath.Base(xrayPath))
	}
	mihomoPath, _ := WriteMihomoConfig(dir, "info", "full")
	if filepath.Base(mihomoPath) != "config.yaml" {
		t.Errorf("Mihomo config name = %q, want config.yaml", filepath.Base(mihomoPath))
	}
}

func TestWriteMihomoChinaSplitConfig(t *testing.T) {
	dir := t.TempDir()
	configPath, err := WriteMihomoConfig(dir, "info", "china-split")
	if err != nil {
		t.Fatalf("WriteMihomoConfig failed: %v", err)
	}
	data, _ := os.ReadFile(configPath)
	content := string(data)
	for _, want := range []string{"GEOSITE,cn,DIRECT", "GEOIP,cn,DIRECT", "MATCH,Proxy"} {
		if !strings.Contains(content, want) {
			t.Errorf("china-split config missing %q", want)
		}
	}
}

func TestWriteXrayProtocolTemplates(t *testing.T) {
	protocols := []struct {
		name string
		want string
	}{
		{"vless", "xtls-rprx-vision"},
		{"trojan", "trojan"},
		{"shadowsocks", "shadowsocks"},
		{"vless-reality", "reality"},
		{"vless-grpc", "grpc"},
		{"anytls", "anytls"},
		{"ss2022", "2022-blake3"},
	}
	for _, tc := range protocols {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p, err := WriteXrayConfig(dir, "info", tc.name, nil)
			if err != nil {
				t.Fatalf("WriteXrayConfig(%s): %v", tc.name, err)
			}
			data, _ := os.ReadFile(p)
			if !strings.Contains(string(data), tc.want) {
				t.Errorf("template %s missing %q", tc.name, tc.want)
			}
		})
	}
}
