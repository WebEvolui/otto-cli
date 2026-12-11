package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const protocolVersion = "2025-06-18"

// mcpClient talks JSON-RPC to the Otto MCP server, the same endpoint the AI assistants use.
type mcpClient struct {
	c        *creds
	session  string
	nextID   int
	ready    bool
	endpoint string
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func newClient(g *globals) (*mcpClient, error) {
	c, err := loadCreds(g.api)
	if err != nil {
		return nil, err
	}
	if c.AccessToken == "" {
		return nil, errNoCreds
	}
	if c.ExpiresAt > 0 && time.Now().Unix() > c.ExpiresAt-60 {
		if err := refresh(c); err != nil {
			return nil, err
		}
	}
	return &mcpClient{c: c, endpoint: g.api + "/mcp/otto"}, nil
}

func (m *mcpClient) post(payload map[string]any) (*http.Response, error) {
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", m.endpoint, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+m.c.AccessToken)
	req.Header.Set("User-Agent", "otto-cli/"+version)
	if m.ready {
		req.Header.Set("MCP-Protocol-Version", protocolVersion)
	}
	if m.session != "" {
		req.Header.Set("MCP-Session-Id", m.session)
	}
	return httpClient.Do(req)
}

// send posts one message and, for a request, returns its result. It refreshes the token once on 401.
func (m *mcpClient) send(method string, params any, notify bool) (json.RawMessage, error) {
	payload := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		payload["params"] = params
	}
	if !notify {
		m.nextID++
		payload["id"] = m.nextID
	}
	resp, err := m.post(payload)
	if err != nil {
		return nil, fmt.Errorf("cannot reach Otto: %w", err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		if err := refresh(m.c); err != nil {
			return nil, err
		}
		if resp, err = m.post(payload); err != nil {
			return nil, fmt.Errorf("cannot reach Otto: %w", err)
		}
		if resp.StatusCode == http.StatusUnauthorized {
			resp.Body.Close()
			return nil, errSessionGone
		}
	}
	defer resp.Body.Close()
	if s := resp.Header.Get("MCP-Session-Id"); s != "" {
		m.session = s
	}
	if notify {
		io.Copy(io.Discard, resp.Body)
		return nil, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("too many requests to Otto: wait a minute and try again")
	}
	var r *rpcResponse
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		r, err = readSSE(resp.Body)
	} else {
		r = &rpcResponse{}
		err = json.NewDecoder(resp.Body).Decode(r)
	}
	if err != nil || r == nil {
		return nil, fmt.Errorf("unexpected answer from Otto (HTTP %d)", resp.StatusCode)
	}
	if r.Error != nil {
		return nil, fmt.Errorf("Otto: %s", r.Error.Message)
	}
	return r.Result, nil
}

func readSSE(body io.Reader) (*rpcResponse, error) {
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	var data strings.Builder
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "data:"):
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		case line == "" && data.Len() > 0:
			r := &rpcResponse{}
			if json.Unmarshal([]byte(data.String()), r) == nil && (r.Result != nil || r.Error != nil) {
				return r, nil
			}
			data.Reset()
		}
	}
	if data.Len() > 0 {
		r := &rpcResponse{}
		if json.Unmarshal([]byte(data.String()), r) == nil {
			return r, nil
		}
	}
	return nil, errors.New("no answer in the event stream")
}

func (m *mcpClient) initialize() error {
	if m.ready {
		return nil
	}
	_, err := m.send("initialize", map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "otto-cli", "version": version},
	}, false)
	if err != nil {
		return err
	}
	m.ready = true
	_, _ = m.send("notifications/initialized", nil, true)
	return nil
}

type tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations"`
}

func (m *mcpClient) listTools() ([]tool, error) {
	if err := m.initialize(); err != nil {
		return nil, err
	}
	raw, err := m.send("tools/list", map[string]any{}, false)
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []tool `json:"tools"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Tools, nil
}

type toolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	Structured json.RawMessage `json:"structuredContent"`
	IsError    bool            `json:"isError"`
	Meta       map[string]any  `json:"_meta"`
}

// text joins the text parts of a tool result.
func (r *toolResult) text() string {
	var parts []string
	for _, c := range r.Content {
		if c.Type == "text" {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func (m *mcpClient) call(name string, args map[string]any) (*toolResult, error) {
	if err := m.initialize(); err != nil {
		return nil, err
	}
	if args == nil {
		args = map[string]any{}
	}
	raw, err := m.send("tools/call", map[string]any{"name": name, "arguments": args}, false)
	if err != nil {
		return nil, err
	}
	r := &toolResult{}
	if err := json.Unmarshal(raw, r); err != nil {
		return nil, fmt.Errorf("unexpected answer from Otto: %w", err)
	}
	return r, nil
}
