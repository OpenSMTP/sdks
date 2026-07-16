package opensmtp

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// coreVersion pins the release of the core engine this SDK downloads when no
// local binary is found. It tracks the protocol version the SDK implements.
const coreVersion = "v1.0.0"

// releaseBaseURL is the GitHub Releases location for the core engine binaries.
const releaseBaseURL = "https://github.com/OpenSMTP/core/releases/download"

// ErrBinaryNotFound is returned when the engine binary cannot be located and
// downloading is disabled.
var ErrBinaryNotFound = errors.New("opensmtp: engine binary not found")

// binaryName is the release asset name for the current OS/architecture.
func binaryName() string {
	name := fmt.Sprintf("opensmtp_%s_%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// cachedBinaryPath is where a downloaded binary is stored, under the user cache
// directory and namespaced by version so upgrades do not collide.
func cachedBinaryPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("opensmtp: locating cache dir: %w", err)
	}
	return filepath.Join(dir, "opensmtp", coreVersion, binaryName()), nil
}

// resolveBinary finds the engine binary using the documented precedence:
// explicit path, then OPENSMTP_BINARY, then PATH, then a cached or freshly
// downloaded release. Downloading only happens when allowDownload is true.
func resolveBinary(ctx context.Context, explicit string, allowDownload bool) (string, error) {
	if explicit != "" {
		if isExecutableFile(explicit) {
			return explicit, nil
		}
		return "", fmt.Errorf("opensmtp: binary %q from WithBinary is not an executable file", explicit)
	}
	if env := os.Getenv("OPENSMTP_BINARY"); env != "" {
		if isExecutableFile(env) {
			return env, nil
		}
		return "", fmt.Errorf("opensmtp: binary %q from OPENSMTP_BINARY is not an executable file", env)
	}
	if path, err := exec.LookPath("opensmtp"); err == nil {
		return path, nil
	}
	cached, err := cachedBinaryPath()
	if err != nil {
		return "", err
	}
	if isExecutableFile(cached) {
		return cached, nil
	}
	if !allowDownload {
		return "", fmt.Errorf("%w: not on PATH and downloading is disabled", ErrBinaryNotFound)
	}
	return Download(ctx)
}

// Download fetches the engine binary for the current platform from GitHub
// Releases into the user cache directory, verifies its SHA-256 against the
// release checksums file, and returns the path. It is safe to call ahead of time
// to pre-warm the cache; if the binary is already present it is returned without
// a network round trip.
func Download(ctx context.Context) (string, error) {
	dest, err := cachedBinaryPath()
	if err != nil {
		return "", err
	}
	if isExecutableFile(dest) {
		return dest, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("opensmtp: creating cache dir: %w", err)
	}

	asset := binaryName()
	want, err := fetchChecksum(ctx, asset)
	if err != nil {
		return "", err
	}

	url := fmt.Sprintf("%s/%s/%s", releaseBaseURL, coreVersion, asset)
	sum, tmp, err := downloadToTemp(ctx, url, filepath.Dir(dest))
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp)

	if !strings.EqualFold(sum, want) {
		return "", fmt.Errorf("opensmtp: checksum mismatch for %s: got %s, want %s", asset, sum, want)
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return "", fmt.Errorf("opensmtp: chmod downloaded binary: %w", err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", fmt.Errorf("opensmtp: installing downloaded binary: %w", err)
	}
	return dest, nil
}

// fetchChecksum downloads the release checksums file and returns the expected
// SHA-256 for the named asset.
func fetchChecksum(ctx context.Context, asset string) (string, error) {
	url := fmt.Sprintf("%s/%s/checksums.txt", releaseBaseURL, coreVersion)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("opensmtp: fetching checksums: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("opensmtp: fetching checksums: unexpected status %s", resp.Status)
	}
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		// Format: "<hex sha256>  <filename>"
		fields := strings.Fields(scanner.Text())
		if len(fields) == 2 && fields[1] == asset {
			return fields[0], nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("opensmtp: reading checksums: %w", err)
	}
	return "", fmt.Errorf("opensmtp: no checksum listed for %s", asset)
}

// downloadToTemp streams url into a temp file in dir and returns its hex SHA-256
// and path. The caller renames it into place after verifying the checksum.
func downloadToTemp(ctx context.Context, url, dir string) (sum, path string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("opensmtp: downloading engine: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("opensmtp: downloading engine: unexpected status %s", resp.Status)
	}

	tmp, err := os.CreateTemp(dir, "download-*.tmp")
	if err != nil {
		return "", "", fmt.Errorf("opensmtp: creating temp file: %w", err)
	}
	defer tmp.Close()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		os.Remove(tmp.Name())
		return "", "", fmt.Errorf("opensmtp: writing download: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), tmp.Name(), nil
}

// isExecutableFile reports whether path is a regular file the OS can execute.
func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}
