package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	AssetName         = "muse-virtual-office-x86_64-alpine-musl"
	ChecksumAssetName = "SHA256SUMS.txt"
)

type LatestRelease struct {
	TagName      string
	HTMLURL      string
	Body         string
	BinaryURL    string
	ChecksumsURL string
}

type UpdateOutcome struct {
	Updated    bool
	From       string
	To         string
	ReleaseURL string
}

func IsNewerVersion(current, latest string) bool {
	parse := func(s string) []int {
		s = strings.TrimSpace(s)
		s = strings.TrimLeft(s, "vV")
		if idx := strings.IndexAny(s, "-+"); idx >= 0 {
			s = s[:idx]
		}
		parts := strings.Split(s, ".")
		out := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(p)
			if err == nil {
				out = append(out, n)
			}
		}
		return out
	}

	a := parse(current)
	b := parse(latest)
	n := max(len(a), len(b))
	for i := 0; i < n; i++ {
		va, vb := 0, 0
		if i < len(a) {
			va = a[i]
		}
		if i < len(b) {
			vb = b[i]
		}
		if vb > va {
			return true
		}
		if vb < va {
			return false
		}
	}
	return false
}

func VerifySHA256Manifest(manifest, assetName string, data []byte) error {
	sum := sha256.Sum256(data)
	actualHex := hex.EncodeToString(sum[:])
	suffix := "/" + assetName

	for _, line := range strings.Split(manifest, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		expectedHex, path := fields[0], fields[1]
		if path == assetName || strings.HasSuffix(path, suffix) {
			if strings.EqualFold(expectedHex, actualHex) {
				return nil
			}
			return fmt.Errorf("SHA256 mismatch untuk %s: expected %s, got %s", assetName, expectedHex, actualHex)
		}
	}
	return fmt.Errorf("entri checksum untuk '%s' tidak ditemukan di %s", assetName, ChecksumAssetName)
}

func FetchLatestRelease(repo string) (*LatestRelease, error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", strings.TrimSpace(repo))
	req, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ai-virtual-office-updater")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal menghubungi GitHub API: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GitHub API mengembalikan HTTP %d", resp.StatusCode)
	}

	var payload struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("payload GitHub Releases tidak valid: %w", err)
	}

	rel := &LatestRelease{
		TagName: strings.TrimSpace(payload.TagName),
		HTMLURL: payload.HTMLURL,
		Body:    payload.Body,
	}
	if rel.HTMLURL == "" {
		rel.HTMLURL = fmt.Sprintf("https://github.com/%s/releases", strings.TrimSpace(repo))
	}
	for _, a := range payload.Assets {
		switch a.Name {
		case AssetName:
			rel.BinaryURL = a.BrowserDownloadURL
		case ChecksumAssetName:
			rel.ChecksumsURL = a.BrowserDownloadURL
		}
	}
	return rel, nil
}

func PerformSelfUpdate(currentVersion, repo string) (UpdateOutcome, error) {
	rel, err := FetchLatestRelease(repo)
	if err != nil {
		return UpdateOutcome{}, err
	}
	if rel.TagName == "" {
		rel.TagName = currentVersion
	}

	if !IsNewerVersion(currentVersion, rel.TagName) {
		return UpdateOutcome{
			Updated:    false,
			From:       currentVersion,
			To:         rel.TagName,
			ReleaseURL: rel.HTMLURL,
		}, nil
	}

	if rel.BinaryURL == "" {
		return UpdateOutcome{}, fmt.Errorf("rilis %s ditemukan, tetapi aset '%s' belum tersedia", rel.TagName, AssetName)
	}

	binBytes, err := downloadBytes(rel.BinaryURL, 180*time.Second)
	if err != nil {
		return UpdateOutcome{}, fmt.Errorf("gagal mengunduh binary %s: %w", rel.TagName, err)
	}
	if len(binBytes) == 0 {
		return UpdateOutcome{}, fmt.Errorf("file binary yang diunduh kosong")
	}

	if rel.ChecksumsURL != "" {
		sumBytes, err := downloadBytes(rel.ChecksumsURL, 15*time.Second)
		if err != nil {
			return UpdateOutcome{}, fmt.Errorf("gagal mengunduh %s: %w", ChecksumAssetName, err)
		}
		if err := VerifySHA256Manifest(string(sumBytes), AssetName, binBytes); err != nil {
			return UpdateOutcome{}, err
		}
	}

	exePath, err := os.Executable()
	if err != nil {
		return UpdateOutcome{}, fmt.Errorf("tidak dapat menentukan path executable: %w", err)
	}
	tmpPath := exePath + ".new"
	if err := os.WriteFile(tmpPath, binBytes, 0o755); err != nil {
		return UpdateOutcome{}, fmt.Errorf("gagal menulis file sementara: %w", err)
	}
	if err := os.Rename(tmpPath, exePath); err != nil {
		_ = os.Remove(tmpPath)
		return UpdateOutcome{}, fmt.Errorf("gagal mengganti binary: %w", err)
	}

	cmd := exec.Command(exePath, "migrate", "--force")
	if out, err := cmd.CombinedOutput(); err != nil {
		return UpdateOutcome{}, fmt.Errorf("migrasi database dengan binary baru gagal: %v (%s)", err, string(out))
	}

	return UpdateOutcome{
		Updated:    true,
		From:       currentVersion,
		To:         rel.TagName,
		ReleaseURL: rel.HTMLURL,
	}, nil
}

func ScheduleInPlaceRestart() {
	go func() {
		time.Sleep(450 * time.Millisecond)
		exe, err := os.Executable()
		if err != nil {
			return
		}
		_ = syscall.Exec(exe, os.Args, os.Environ())
	}()
}

func downloadBytes(url string, timeout time.Duration) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ai-virtual-office-updater")
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
