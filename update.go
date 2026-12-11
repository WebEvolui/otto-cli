package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Releases are plain files on the Otto site: latest.txt, checksums.txt and otto-<os>-<arch>[.exe].
var downloadBase = "https://secondbrain.webevolui.com/cli"

func fetch(u string) ([]byte, error) {
	resp, err := httpClient.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d for %s", resp.StatusCode, u)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

func assetName() string {
	n := "otto-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		n += ".exe"
	}
	return n
}

func cmdUpdate() int {
	if b := os.Getenv("OTTO_DOWNLOAD_BASE"); b != "" {
		downloadBase = strings.TrimRight(b, "/")
	}
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil && strings.Contains(real, "/Cellar/") {
			fmt.Println("Installed with Homebrew. Update with: " + bold("brew upgrade otto"))
			return 0
		}
	}
	latest, err := fetch(downloadBase + "/latest.txt")
	if err != nil {
		fail("cannot check for updates: %v", err)
		return 1
	}
	want := strings.TrimSpace(string(latest))
	if want == version {
		ok("Otto CLI %s is the latest.", version)
		return 0
	}
	sp := startSpinner("Downloading Otto CLI " + want + "…")
	bin, err := fetch(downloadBase + "/" + want + "/" + assetName())
	sums, err2 := fetch(downloadBase + "/" + want + "/checksums.txt")
	sp.Stop()
	if err != nil || err2 != nil {
		fail("download failed: %v %v", err, err2)
		return 1
	}
	sum := sha256.Sum256(bin)
	if !strings.Contains(string(sums), hex.EncodeToString(sum[:])+"  "+assetName()) {
		fail("checksum does not match: update stopped")
		return 1
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		fail("cannot find the installed CLI: %v", err)
		return 1
	}
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		fail("cannot write %s: %v (try the install command again)", tmp, err)
		return 1
	}
	if runtime.GOOS == "windows" {
		// A running .exe cannot be replaced, but it can be renamed away.
		_ = os.Remove(exe + ".old")
		_ = os.Rename(exe, exe+".old")
	}
	if err := os.Rename(tmp, exe); err != nil {
		fail("cannot replace %s: %v", exe, err)
		return 1
	}
	ok("Updated Otto CLI %s → %s", version, want)
	return 0
}
