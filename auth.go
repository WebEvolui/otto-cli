package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type authMeta struct {
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RegistrationEndpoint  string `json:"registration_endpoint"`
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

func discover(api string) (*authMeta, error) {
	resp, err := httpClient.Get(api + "/.well-known/oauth-authorization-server")
	if err != nil {
		return nil, fmt.Errorf("cannot reach Otto: %w", err)
	}
	defer resp.Body.Close()
	m := &authMeta{}
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(m) != nil || m.TokenEndpoint == "" {
		return nil, fmt.Errorf("Otto sign-in is not available right now (HTTP %d)", resp.StatusCode)
	}
	return m, nil
}

func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// listenLoopback takes a fixed port first, so the registered redirect URI (and client) can be reused.
func listenLoopback() (net.Listener, error) {
	for _, p := range []int{53682, 53683, 53684, 53685} {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			return l, nil
		}
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func register(m *authMeta, redirect string) (string, error) {
	host, _ := os.Hostname()
	name := "Otto CLI"
	if host != "" {
		name = "Otto CLI (" + oneLine(strings.TrimSuffix(host, ".local"), 40) + ")"
	}
	body, _ := json.Marshal(map[string]any{
		"client_name":                name,
		"redirect_uris":              []string{redirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	resp, err := httpClient.Post(m.RegistrationEndpoint, "application/json", strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		ClientID string `json:"client_id"`
		Error    string `json:"error_description"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out.ClientID == "" {
		return "", fmt.Errorf("Otto refused the CLI registration (HTTP %d) %s", resp.StatusCode, out.Error)
	}
	return out.ClientID, nil
}

func openBrowser(u string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", u).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	default:
		return exec.Command("xdg-open", u).Start()
	}
}

const donePage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Otto CLI</title><style>
body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0c1119;color:#eef5ff;font:17px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
.c{background:#131c28;border:1px solid #29394a;border-radius:22px;padding:36px 40px;text-align:center;max-width:420px}
.o{width:72px;height:72px;border-radius:50%%;margin:0 auto 18px;background:#87f5cf;display:grid;place-items:center;font-size:34px;color:#0c1119}
h1{font-size:24px;margin:0 0 8px}p{color:#a6bbce;margin:0}</style></head>
<body><div class="c"><div class="o">%s</div><h1>%s</h1><p>%s</p></div></body></html>`

func cmdLogin(g *globals) int {
	if isTTY(os.Stdout) {
		fmt.Println(mint(logo))
		fmt.Println()
	}
	m, err := discover(g.api)
	if err != nil {
		fail("%v", err)
		return 1
	}
	l, err := listenLoopback()
	if err != nil {
		fail("cannot open a local port for the sign-in: %v", err)
		return 1
	}
	defer l.Close()
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", l.Addr().(*net.TCPAddr).Port)

	old, _ := loadCreds(g.api)
	clientID := ""
	if old != nil && old.RedirectURI == redirect {
		clientID = old.ClientID
	}
	if clientID == "" {
		if clientID, err = register(m, redirect); err != nil {
			fail("%v", err)
			return 1
		}
	}

	verifier := randomString(48)
	sum := sha256.Sum256([]byte(verifier))
	state := randomString(24)
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"scope":                 {"mcp:use"},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		"resource":              {g.api + "/mcp/otto"},
	}
	authURL := m.AuthorizationEndpoint + "?" + q.Encode()

	type result struct{ code, err string }
	done := make(chan result, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		v := r.URL.Query()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		res := result{}
		switch {
		case v.Get("state") != state:
			res.err = "the sign-in answer did not match this login (state)"
		case v.Get("error") != "":
			res.err = v.Get("error")
			if d := v.Get("error_description"); d != "" {
				res.err += ": " + d
			}
		case v.Get("code") == "":
			res.err = "no authorization code came back"
		default:
			res.code = v.Get("code")
		}
		if res.err != "" {
			fmt.Fprintf(w, donePage, "!", "Sign-in failed", html.EscapeString(res.err))
		} else {
			fmt.Fprintf(w, donePage, "✓", "You are signed in", "Go back to the terminal. You can close this tab.")
		}
		select {
		case done <- res:
		default:
		}
	})}
	go func() { _ = srv.Serve(l) }()
	defer srv.Shutdown(context.Background())

	fmt.Println(bold("Sign in to Otto in your browser."))
	fmt.Println(dim("Tick \"Allow creating, editing and deleting\" if the CLI should write."))
	if g.noBrowser || openBrowser(authURL) != nil {
		fmt.Println("\nOpen this link:")
	} else {
		fmt.Println(dim("\nIf the browser did not open, use this link:"))
	}
	fmt.Println(mint(authURL))
	fmt.Println()

	sp := startSpinner("Waiting for you to approve in the browser…")
	var res result
	select {
	case res = <-done:
	case <-time.After(10 * time.Minute):
		res.err = "timed out after 10 minutes"
	}
	sp.Stop()
	if res.err != "" {
		fail("Sign-in failed: %s", res.err)
		return 1
	}

	c := &creds{API: g.api, ClientID: clientID, RedirectURI: redirect}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {res.code},
		"redirect_uri":  {redirect},
		"client_id":     {clientID},
		"code_verifier": {verifier},
	}
	if err := tokenRequest(m.TokenEndpoint, form, c); err != nil {
		fail("%v", err)
		return 1
	}
	if err := saveCreds(c); err != nil {
		fail("cannot save the sign-in: %v", err)
		return 1
	}
	where := credsFile()
	if useKeychain() {
		where = "macOS Keychain"
	}
	ok("Signed in to Otto. Token saved in %s.", where)
	fmt.Println(dim("Try: otto notes search   ·   otto tasks list   ·   otto help"))
	return 0
}

func tokenRequest(endpoint string, form url.Values, c *creds) error {
	resp, err := httpClient.PostForm(endpoint, form)
	if err != nil {
		return fmt.Errorf("cannot reach Otto: %w", err)
	}
	defer resp.Body.Close()
	var t struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&t)
	if t.AccessToken == "" {
		if t.Error == "" {
			t.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("Otto did not give a token: %s %s", t.Error, t.Description)
	}
	c.AccessToken = t.AccessToken
	if t.RefreshToken != "" {
		c.RefreshToken = t.RefreshToken
	}
	c.ExpiresAt = 0
	if t.ExpiresIn > 0 {
		c.ExpiresAt = time.Now().Unix() + t.ExpiresIn
	}
	return nil
}

var errSessionGone = errors.New("your Otto sign-in expired or was disconnected: run `otto login`")

// refresh swaps the refresh token for a new access token and saves it.
func refresh(c *creds) error {
	if c.RefreshToken == "" {
		return errSessionGone
	}
	m, err := discover(c.API)
	if err != nil {
		return err
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.RefreshToken}, "client_id": {c.ClientID}, "scope": {"mcp:use"}}
	if err := tokenRequest(m.TokenEndpoint, form, c); err != nil {
		return errSessionGone
	}
	return saveCreds(c)
}

func cmdLogout(g *globals) int {
	if _, err := loadCreds(g.api); err != nil {
		ok("Already signed out.")
		return 0
	}
	deleteCreds(g.api)
	ok("Signed out on this computer.")
	fmt.Println(dim("To revoke the access everywhere, remove \"Otto CLI\" in Otto > Settings > Integrations."))
	return 0
}
