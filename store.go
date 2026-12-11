package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Credentials of one Otto sign-in. Kept in the macOS Keychain, or in a 0600 file elsewhere.
type creds struct {
	API          string `json:"api"`
	ClientID     string `json:"client_id"`
	RedirectURI  string `json:"redirect_uri"`
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	ExpiresAt    int64  `json:"expires_at,omitempty"`
}

const keychainService = "otto-cli"

var errNoCreds = errors.New("not signed in: run `otto login`")

func configDir() string {
	if d := os.Getenv("OTTO_CONFIG_DIR"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "otto")
		}
	}
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, "otto")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "otto")
}

func credsFile() string { return filepath.Join(configDir(), "credentials.json") }

func useKeychain() bool {
	if os.Getenv("OTTO_CONFIG_DIR") != "" || runtime.GOOS != "darwin" {
		return false
	}
	_, err := exec.LookPath("security")
	return err == nil
}

func loadCreds(api string) (*creds, error) {
	var raw []byte
	if useKeychain() {
		out, err := exec.Command("security", "find-generic-password", "-s", keychainService, "-a", api, "-w").Output()
		if err != nil {
			return nil, errNoCreds
		}
		raw = []byte(strings.TrimSpace(string(out)))
	} else {
		all := map[string]*creds{}
		b, err := os.ReadFile(credsFile())
		if err != nil {
			return nil, errNoCreds
		}
		if json.Unmarshal(b, &all) != nil || all[api] == nil {
			return nil, errNoCreds
		}
		return all[api], nil
	}
	c := &creds{}
	if err := json.Unmarshal(raw, c); err != nil {
		return nil, errNoCreds
	}
	return c, nil
}

func saveCreds(c *creds) error {
	b, _ := json.Marshal(c)
	if useKeychain() {
		// -U updates the item when it already exists.
		return exec.Command("security", "add-generic-password", "-U", "-s", keychainService, "-a", c.API,
			"-l", "Otto CLI", "-w", string(b)).Run()
	}
	all := map[string]*creds{}
	if old, err := os.ReadFile(credsFile()); err == nil {
		_ = json.Unmarshal(old, &all)
	}
	all[c.API] = c
	out, _ := json.MarshalIndent(all, "", "  ")
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	tmp := credsFile() + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, credsFile())
}

func deleteCreds(api string) {
	if useKeychain() {
		_ = exec.Command("security", "delete-generic-password", "-s", keychainService, "-a", api).Run()
		return
	}
	all := map[string]*creds{}
	if old, err := os.ReadFile(credsFile()); err == nil {
		_ = json.Unmarshal(old, &all)
	}
	delete(all, api)
	out, _ := json.MarshalIndent(all, "", "  ")
	_ = os.WriteFile(credsFile(), out, 0o600)
}
