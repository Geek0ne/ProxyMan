package engine

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	apiHTTPTimeout      = 30 * time.Second
	downloadHTTPTimeout = 5 * time.Minute
	maxDownloadSize     = 256 * 1024 * 1024 // 256 MB safety cap
)

// EngineRelease holds metadata for downloading an engine binary from GitHub.
type EngineRelease struct {
	Name        string                             // human-readable name e.g. "Xray-core"
	BinaryName  string                             // name of binary inside archive e.g. "xray"
	ArchiveName string                             // archive file name substring e.g. "Xray-linux-64.zip"
	MatchAsset  func(name string) bool             // optional custom asset matcher
	Owner       string                             // GitHub owner
	Repo        string                             // GitHub repo
	IsZip       bool                               // true for .zip, false for .tar.gz / .gz
	PostExtract func(dir, binaryPath string) error // optional post-extraction hook
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

// resolveRelease fetches the latest GitHub release and selects the target and optional checksum assets.
func resolveRelease(client *http.Client, rel EngineRelease, apiBase string) (*githubAsset, *githubAsset, string, error) {
	if apiBase == "" {
		apiBase = "https://api.github.com"
	}
	apiURL := fmt.Sprintf("%s/repos/%s/%s/releases/latest", strings.TrimRight(apiBase, "/"), rel.Owner, rel.Repo)

	urls := []string{apiURL}
	if apiBase == "https://api.github.com" {
		urls = append(urls, "https://ghfast.top/"+apiURL)
	}

	var (
		body    []byte
		lastErr error
	)
	for _, u := range urls {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "ProxyMan")

		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("fetch latest release from %s: %w", u, err)
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("read release info: %w", readErr)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("GitHub API returned %d", resp.StatusCode)
			continue
		}
		body = data
		lastErr = nil
		break
	}
	if lastErr != nil {
		return nil, nil, "", lastErr
	}

	var release githubRelease
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, nil, "", fmt.Errorf("parse release json: %w", err)
	}

	target := selectAsset(release.Assets, rel)
	if target == nil {
		return nil, nil, "", fmt.Errorf("matching asset not found in latest release %s", release.TagName)
	}

	checksumAsset := selectChecksumAsset(release.Assets, target.Name)
	return target, checksumAsset, release.TagName, nil
}

func selectAsset(assets []githubAsset, rel EngineRelease) *githubAsset {
	for i := range assets {
		a := &assets[i]
		lower := strings.ToLower(a.Name)
		if strings.HasSuffix(lower, ".dgst") || strings.HasSuffix(lower, ".sha256") {
			continue
		}
		if rel.MatchAsset != nil {
			if rel.MatchAsset(a.Name) {
				return a
			}
			continue
		}
		if rel.ArchiveName != "" && strings.Contains(a.Name, rel.ArchiveName) {
			return a
		}
	}
	return nil
}

func selectChecksumAsset(assets []githubAsset, targetName string) *githubAsset {
	candidates := []string{
		targetName + ".dgst",
		targetName + ".sha256",
		"checksums.txt",
		"sha256sums",
		"sha256sums.txt",
	}
	for _, want := range candidates {
		for i := range assets {
			if strings.EqualFold(assets[i].Name, want) {
				return &assets[i]
			}
		}
	}
	return nil
}

// DownloadEngine downloads an engine release, verifies SHA256 when published, extracts it, and installs the binary.
func DownloadEngine(rel EngineRelease, engineDir string) (string, string, error) {
	if err := os.MkdirAll(engineDir, 0o755); err != nil {
		return "", "", fmt.Errorf("create engine dir: %w", err)
	}

	apiClient := &http.Client{Timeout: apiHTTPTimeout}
	dlClient := &http.Client{Timeout: downloadHTTPTimeout}

	fmt.Printf("  Resolving latest %s release from GitHub...\n", rel.Name)
	asset, checksumAsset, tag, err := resolveRelease(apiClient, rel, "")
	if err != nil {
		return "", "", fmt.Errorf("resolve release: %w", err)
	}
	fmt.Printf("  Found %s version: %s\n", rel.Name, tag)
	fmt.Printf("  Downloading %s...\n", asset.Name)

	tmpFile, err := os.CreateTemp(engineDir, "download-*")
	if err != nil {
		return "", "", fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()
	defer os.Remove(tmpPath)

	hash, err := downloadWithFallback(dlClient, asset.BrowserDownloadURL, tmpPath)
	if err != nil {
		return "", "", fmt.Errorf("download: %w", err)
	}
	fmt.Printf("  SHA256: %s\n", hash)

	if err := verifyChecksum(apiClient, asset, checksumAsset, hash); err != nil {
		return "", "", fmt.Errorf("checksum verification failed: %w", err)
	}

	binaryPath := filepath.Join(engineDir, rel.BinaryName)
	lowerName := strings.ToLower(asset.Name)
	switch {
	case rel.IsZip || strings.HasSuffix(lowerName, ".zip"):
		err = extractZip(tmpPath, engineDir)
	case strings.HasSuffix(lowerName, ".tar.gz") || strings.HasSuffix(lowerName, ".tgz"):
		err = extractTarGz(tmpPath, engineDir)
	case strings.HasSuffix(lowerName, ".gz"):
		err = extractGzip(tmpPath, binaryPath)
	default:
		err = fmt.Errorf("unsupported archive format: %s", asset.Name)
	}
	if err != nil {
		return "", "", fmt.Errorf("extract: %w", err)
	}

	if rel.PostExtract != nil {
		if err := rel.PostExtract(engineDir, binaryPath); err != nil {
			return "", "", fmt.Errorf("post-extract: %w", err)
		}
	}

	if err := os.Chmod(binaryPath, 0o755); err != nil {
		return "", "", fmt.Errorf("chmod: %w", err)
	}

	versionFile := filepath.Join(engineDir, "version")
	if err := os.WriteFile(versionFile, []byte(tag+"\n"+hash+"\n"), 0o644); err != nil {
		return "", "", fmt.Errorf("write version file: %w", err)
	}

	return binaryPath, hash, nil
}

func downloadWithFallback(client *http.Client, rawURL, destPath string) (string, error) {
	urls := []string{}
	if strings.Contains(rawURL, "github.com") {
		urls = append(urls, "https://ghfast.top/"+rawURL, rawURL)
	} else {
		urls = append(urls, rawURL)
	}

	var lastErr error
	for _, u := range urls {
		if strings.Contains(u, "ghfast.top") {
			fmt.Println("  Using mirror: ghfast.top")
		}
		hash, err := downloadToFile(client, u, destPath)
		if err == nil {
			return hash, nil
		}
		lastErr = err
	}
	return "", lastErr
}

func downloadToFile(client *http.Client, dlURL, destPath string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, dlURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "ProxyMan")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, dlURL)
	}

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}

	h := sha256.New()
	limited := io.LimitReader(resp.Body, maxDownloadSize)
	if _, err := io.Copy(io.MultiWriter(out, h), limited); err != nil {
		out.Close()
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyChecksum(client *http.Client, asset, checksumAsset *githubAsset, computedHash string) error {
	// 1. Prefer GitHub's asset digest field when available.
	if strings.HasPrefix(strings.ToLower(asset.Digest), "sha256:") {
		expected := strings.ToLower(strings.TrimPrefix(strings.ToLower(asset.Digest), "sha256:"))
		if !strings.EqualFold(computedHash, expected) {
			return fmt.Errorf("expected %s, got %s", expected, computedHash)
		}
		fmt.Println("  ✓ SHA256 verified (release digest)")
		return nil
	}

	// 2. Fallback to checksum asset file (.dgst / .sha256 / checksums.txt).
	if checksumAsset == nil {
		fmt.Println("  ! No published SHA256 checksum found for this release; skipping verification")
		return nil
	}

	content, err := fetchChecksumText(client, checksumAsset.BrowserDownloadURL)
	if err != nil {
		fmt.Printf("  ! Could not fetch checksum file %s: %v; skipping verification\n", checksumAsset.Name, err)
		return nil
	}

	expected, ok := parseExpectedSHA256(content, asset.Name)
	if !ok {
		fmt.Printf("  ! No SHA256 entry for %s in %s; skipping verification\n", asset.Name, checksumAsset.Name)
		return nil
	}

	if !strings.EqualFold(computedHash, expected) {
		return fmt.Errorf("expected %s (from %s), got %s", expected, checksumAsset.Name, computedHash)
	}
	fmt.Printf("  ✓ SHA256 verified (%s)\n", checksumAsset.Name)
	return nil
}

func fetchChecksumText(client *http.Client, rawURL string) (string, error) {
	urls := []string{rawURL}
	if strings.Contains(rawURL, "github.com") {
		urls = []string{"https://ghfast.top/" + rawURL, rawURL}
	}

	var lastErr error
	for _, u := range urls {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", "ProxyMan")

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		return string(data), nil
	}
	return "", lastErr
}

// parseExpectedSHA256 parses Xray .dgst files and standard sha256sum outputs.
func parseExpectedSHA256(content, targetName string) (string, bool) {
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		upper := strings.ToUpper(line)
		// Xray .dgst format: "SHA2-256= <hex>" or "SHA256= <hex>"
		if strings.HasPrefix(upper, "SHA2-256=") || strings.HasPrefix(upper, "SHA256=") {
			parts := strings.SplitN(line, "=", 2)
			h := strings.TrimSpace(parts[1])
			if isSHA256Hex(h) {
				return strings.ToLower(h), true
			}
		}

		// Standard sha256sum format: "<hex>  <filename>" or single-hash file
		fields := strings.Fields(line)
		if len(fields) == 1 && isSHA256Hex(fields[0]) {
			return strings.ToLower(fields[0]), true
		}
		if len(fields) >= 2 && isSHA256Hex(fields[0]) {
			name := strings.TrimPrefix(fields[1], "*")
			if filepath.Base(name) == filepath.Base(targetName) {
				return strings.ToLower(fields[0]), true
			}
		}
	}
	return "", false
}

func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func safeJoin(destDir, name string) (string, error) {
	cleanDest := filepath.Clean(destDir)
	target := filepath.Join(cleanDest, name)
	rel, err := filepath.Rel(cleanDest, target)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("archive entry escapes destination directory: %s", name)
	}
	return target, nil
}

func extractGzip(archivePath, destPath string) error {
	in, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open gz: %w", err)
	}
	defer in.Close()

	gr, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf("read gz header: %w", err)
	}
	defer gr.Close()

	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("create output binary: %w", err)
	}

	if _, err := io.Copy(out, io.LimitReader(gr, maxDownloadSize)); err != nil {
		out.Close()
		return fmt.Errorf("decompress gz: %w", err)
	}
	return out.Close()
}

func extractTarGz(archivePath, destDir string) error {
	in, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("open tar.gz: %w", err)
	}
	defer in.Close()

	gr, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf("read gzip header: %w", err)
	}
	defer gr.Close()

	tr := tar.NewReader(gr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar entry: %w", err)
		}

		fpath, err := safeJoin(destDir, hdr.Name)
		if err != nil {
			return err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(fpath, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(fpath), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(fpath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, io.LimitReader(tr, maxDownloadSize))
			closeErr := out.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
	}
	return nil
}

func extractZip(archivePath, destDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer r.Close()

	for _, f := range r.File {
		// Skip symlinks to prevent escaping destDir.
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}

		fpath, err := safeJoin(destDir, f.Name)
		if err != nil {
			return err
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(fpath, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(fpath), 0o755); err != nil {
			return err
		}

		mode := f.Mode() & 0o777
		if mode == 0 {
			mode = 0o644
		}
		outFile, err := os.OpenFile(fpath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			outFile.Close()
			return err
		}

		_, copyErr := io.Copy(outFile, io.LimitReader(rc, maxDownloadSize))
		rc.Close()
		closeErr := outFile.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
