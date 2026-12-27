package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

var version = "dev"

const defaultAPI = "https://api-secondbrain.webevolui.com"

type globals struct {
	api       string
	json      bool
	noBrowser bool
}

const usage = `Otto CLI: your Otto notes, tasks and shared texts, in the terminal.
The same tools AI assistants get through the Otto MCP server, nothing more.

Usage:
  otto login                     Sign in with your browser (Google or Apple)
  otto logout                    Forget the sign-in on this computer
  otto status                    Show if you are signed in

  otto notes [words]             Search notes (all notes when no words)
  otto note add <title>          Create a note       --body TEXT|-  --pin
  otto tasks [words]             List tasks          --status open|done|all
  otto task add <title>          Create a task       --body  --due YYYY-MM-DD  --time HH:MM
                                                     --priority low|normal|urgent
  otto task done <id>            Mark a task done    (otto task undo <id> to reopen)
  otto get <id>                  Show one note or task
  otto edit <id>                 Change it           --title --body --pin --unpin --done --undone
                                                     --due --time --priority (use "none" to clear)
  otto delete <id>               Delete it (asks first; --yes to skip)

  otto share send <text>         Send text to your Otto devices (or pipe it: echo hi | otto share send)
                                 --needs-reply  when you expect an answer (shows a badge in Otto)
  otto share list                Texts that arrived (from apps and agents)
  otto share get <id>            The full text of one

  otto agent send --to NAME <text>   Message another AI agent of your account (otto agent help)
  otto agent inbox | get | reply | wait | name | list

  otto tools                     List the Otto MCP tools
  otto call <tool> [k=v ...]     Call any tool (or one JSON object)
  otto update                    Update the CLI
  otto version

Flags (anywhere):
  --json         Print the raw JSON answer (best for scripts and AI agents)
  --limit N      How many items
  --no-browser   Print the sign-in link instead of opening it

Docs: https://secondbrain.webevolui.com/cli.html
`

func main() { os.Exit(run(os.Args[1:])) }

// parsed holds positionals and --flags of one command, in any order.
type parsed struct {
	pos   []string
	flags map[string]string
}

var boolFlags = map[string]bool{"json": true, "pin": true, "unpin": true, "done": true, "undone": true,
	"yes": true, "y": true, "needs-reply": true, "awaiting-reply": true, "no-browser": true, "help": true, "h": true, "version": true, "v": true}

func parse(args []string) parsed {
	p := parsed{flags: map[string]string{}}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			p.pos = append(p.pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" || len(a) < 2 {
			p.pos = append(p.pos, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		if k, v, found := strings.Cut(name, "="); found {
			p.flags[k] = v
			continue
		}
		if boolFlags[name] {
			p.flags[name] = "true"
			continue
		}
		if i+1 < len(args) {
			p.flags[name] = args[i+1]
			i++
		} else {
			p.flags[name] = ""
		}
	}
	return p
}

func (p parsed) has(k string) bool { _, ok := p.flags[k]; return ok }

func run(args []string) int {
	p := parse(args)
	g := &globals{api: strings.TrimRight(os.Getenv("OTTO_API_URL"), "/"), json: p.has("json"), noBrowser: p.has("no-browser")}
	if v, ok := p.flags["api"]; ok {
		g.api = strings.TrimRight(v, "/")
	}
	if g.api == "" {
		g.api = defaultAPI
	}
	if p.has("version") || p.has("v") {
		fmt.Println("otto " + version)
		return 0
	}
	if (len(p.pos) == 0 || p.has("help") || p.has("h")) && !(len(p.pos) > 0 && p.pos[0] == "agent") {
		fmt.Print(usage)
		return 0
	}
	cmd, rest := p.pos[0], p.pos[1:]
	sub := ""
	if len(rest) > 0 {
		sub = rest[0]
	}
	switch cmd {
	case "help":
		fmt.Print(usage)
		return 0
	case "version":
		fmt.Println("otto " + version)
		return 0
	case "login":
		return cmdLogin(g)
	case "logout":
		return cmdLogout(g)
	case "status", "whoami":
		return cmdStatus(g)
	case "update", "upgrade":
		return cmdUpdate()
	case "notes", "search":
		if sub == "search" || sub == "list" {
			rest = rest[1:]
		}
		return callTool(g, "search-notes", args0(map[string]any{"query": strings.Join(rest, " ")}, p, "limit"))
	case "tasks":
		if sub == "list" || sub == "search" {
			rest = rest[1:]
		}
		return callTool(g, "list-tasks", args0(map[string]any{"query": strings.Join(rest, " "), "status": p.flags["status"]}, p, "limit"))
	case "note":
		switch sub {
		case "add", "new", "create":
			return createNote(g, p, rest[1:])
		}
	case "task":
		switch sub {
		case "add", "new", "create":
			return createTask(g, p, rest[1:])
		case "done", "undo":
			if len(rest) < 2 {
				fail("usage: otto task %s <id>", sub)
				return 2
			}
			return callTool(g, "update-item", map[string]any{"id": rest[1], "done": sub == "done"})
		}
	case "get", "show":
		if len(rest) != 1 {
			fail("usage: otto get <id>")
			return 2
		}
		return callTool(g, "get-item", map[string]any{"id": rest[0]})
	case "edit", "update-item":
		return editItem(g, p, rest)
	case "delete", "rm":
		return deleteItem(g, p, rest)
	case "share", "transfers":
		switch sub {
		case "send":
			return shareSend(g, p, rest[1:])
		case "list", "":
			return callTool(g, "list-transfers", args0(map[string]any{}, p, "limit"))
		case "get":
			if len(rest) != 2 {
				fail("usage: otto share get <id>")
				return 2
			}
			return callTool(g, "get-transfer", map[string]any{"id": rest[1]})
		}
	case "agent", "agents":
		return cmdAgent(g, p, rest)
	case "tools":
		return cmdTools(g)
	case "call":
		return cmdCall(g, rest)
	}
	fail("unknown command: %s", strings.Join(p.pos, " "))
	fmt.Fprintln(os.Stderr, dim("Run `otto help` to see the commands."))
	return 2
}

// args0 drops empty strings and adds integer flags.
func args0(m map[string]any, p parsed, ints ...string) map[string]any {
	for k, v := range m {
		if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
			delete(m, k)
		}
	}
	for _, k := range ints {
		if v, ok := p.flags[k]; ok {
			if n, err := strconv.Atoi(v); err == nil {
				m[k] = n
			}
		}
	}
	return m
}

func readBody(v string) string {
	if v != "-" {
		return v
	}
	b, _ := io.ReadAll(os.Stdin)
	return strings.TrimRight(string(b), "\n")
}

func optional(m map[string]any, p parsed, flag, key string) {
	if v, ok := p.flags[flag]; ok {
		if v == "none" || v == "null" {
			m[key] = nil
		} else {
			m[key] = readBody(v)
		}
	}
}

func createNote(g *globals, p parsed, rest []string) int {
	if len(rest) == 0 {
		fail("usage: otto note add <title> [--body TEXT|-] [--pin]")
		return 2
	}
	a := map[string]any{"title": strings.Join(rest, " ")}
	optional(a, p, "body", "body")
	if p.has("pin") {
		a["pinned"] = true
	}
	return callTool(g, "create-note", a)
}

func createTask(g *globals, p parsed, rest []string) int {
	if len(rest) == 0 {
		fail("usage: otto task add <title> [--due YYYY-MM-DD] [--time HH:MM] [--priority low|normal|urgent]")
		return 2
	}
	a := map[string]any{"title": strings.Join(rest, " ")}
	optional(a, p, "body", "body")
	optional(a, p, "due", "due_date")
	optional(a, p, "time", "due_time")
	optional(a, p, "priority", "priority")
	return callTool(g, "create-task", a)
}

func editItem(g *globals, p parsed, rest []string) int {
	if len(rest) != 1 {
		fail("usage: otto edit <id> [--title ...] [--body ...] [--done] ...")
		return 2
	}
	a := map[string]any{"id": rest[0]}
	optional(a, p, "title", "title")
	optional(a, p, "body", "body")
	optional(a, p, "due", "due_date")
	optional(a, p, "time", "due_time")
	optional(a, p, "priority", "priority")
	if p.has("pin") {
		a["pinned"] = true
	}
	if p.has("unpin") {
		a["pinned"] = false
	}
	if p.has("done") {
		a["done"] = true
	}
	if p.has("undone") {
		a["done"] = false
	}
	if len(a) == 1 {
		fail("nothing to change: pass --title, --body, --done, --due, ...")
		return 2
	}
	return callTool(g, "update-item", a)
}

func deleteItem(g *globals, p parsed, rest []string) int {
	if len(rest) != 1 {
		fail("usage: otto delete <id> [--yes]")
		return 2
	}
	if !p.has("yes") && !p.has("y") {
		if !isTTY(os.Stdin) {
			fail("refusing to delete without a question: pass --yes")
			return 2
		}
		m, err := newClient(g)
		if err != nil {
			fail("%v", err)
			return 1
		}
		title := rest[0]
		if r, err := m.call("get-item", map[string]any{"id": rest[0]}); err == nil && !r.IsError {
			var body struct {
				Items []map[string]any `json:"items"`
			}
			if json.Unmarshal([]byte(r.text()), &body) == nil && len(body.Items) == 1 {
				title = fmt.Sprint(body.Items[0]["title"])
			}
		}
		fmt.Printf("Delete %s on all your devices? [y/N] ", bold("\""+title+"\""))
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" && a != "s" && a != "sim" {
			fmt.Println("Kept.")
			return 1
		}
	}
	return callTool(g, "delete-item", map[string]any{"id": rest[0]})
}

func shareSend(g *globals, p parsed, rest []string) int {
	text := strings.Join(rest, " ")
	if text == "" || text == "-" {
		if isTTY(os.Stdin) {
			fail("usage: otto share send <text>   (or pipe text into it)")
			return 2
		}
		b, _ := io.ReadAll(os.Stdin)
		text = strings.TrimRight(string(b), "\n")
	}
	a := map[string]any{"text": text}
	if v, ok := p.flags["source"]; ok {
		a["source"] = v
	} else if h, _ := os.Hostname(); h != "" {
		a["source"] = oneLine("Otto CLI on "+strings.TrimSuffix(h, ".local"), 60)
	}
	if p.has("needs-reply") {
		a["needs_reply"] = true
	}
	return callTool(g, "send-transfer", a)
}

func cmdStatus(g *globals) int {
	m, err := newClient(g)
	if err != nil {
		fail("%v", err)
		return 1
	}
	tools, err := m.listTools()
	if err != nil {
		fail("%v", err)
		return 1
	}
	if g.json {
		out, _ := json.Marshal(map[string]any{"signed_in": true, "api": g.api, "tools": len(tools)})
		fmt.Println(string(out))
		return 0
	}
	ok("Signed in to %s · %d tools", g.api, len(tools))
	return 0
}

func cmdTools(g *globals) int {
	m, err := newClient(g)
	if err != nil {
		fail("%v", err)
		return 1
	}
	tools, err := m.listTools()
	if err != nil {
		fail("%v", err)
		return 1
	}
	if g.json {
		out, _ := json.MarshalIndent(tools, "", "  ")
		fmt.Println(string(out))
		return 0
	}
	for _, t := range tools {
		mode := mint("read ")
		if ro, _ := t.Annotations["readOnlyHint"].(bool); !ro {
			mode = yellow("write")
		}
		fmt.Printf("%s  %-16s %s\n", mode, bold(t.Name), dim(oneLine(t.Title, 60)))
		props, _ := t.InputSchema["properties"].(map[string]any)
		req := map[string]bool{}
		if r, ok := t.InputSchema["required"].([]any); ok {
			for _, x := range r {
				req[fmt.Sprint(x)] = true
			}
		}
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			mark := " "
			if req[k] {
				mark = "*"
			}
			desc := ""
			if pm, ok := props[k].(map[string]any); ok {
				desc = fmt.Sprint(pm["description"])
			}
			fmt.Printf("         %s%-12s %s\n", mark, k, dim(oneLine(desc, 70)))
		}
	}
	return 0
}

// cmdCall calls any tool: otto call list-tasks status=all limit=5, or otto call create-note '{"title":"x"}'.
func cmdCall(g *globals, rest []string) int {
	if len(rest) == 0 {
		fail("usage: otto call <tool> [key=value ...|JSON]")
		return 2
	}
	a := map[string]any{}
	if len(rest) == 2 && strings.HasPrefix(strings.TrimSpace(rest[1]), "{") {
		if err := json.Unmarshal([]byte(rest[1]), &a); err != nil {
			fail("bad JSON: %v", err)
			return 2
		}
	} else {
		for _, kv := range rest[1:] {
			k, v, found := strings.Cut(kv, "=")
			if !found {
				fail("expected key=value, got %q", kv)
				return 2
			}
			var j any
			if json.Unmarshal([]byte(v), &j) == nil {
				a[k] = j
			} else {
				a[k] = v
			}
		}
	}
	return callTool(g, rest[0], a)
}

func callTool(g *globals, name string, a map[string]any) int {
	m, err := newClient(g)
	if err != nil {
		fail("%v", err)
		return 1
	}
	r, err := m.call(name, a)
	if err != nil {
		fail("%v", err)
		return 1
	}
	text := r.text()
	if r.IsError {
		if g.json {
			out, _ := json.Marshal(map[string]any{"error": text})
			fmt.Println(string(out))
		} else {
			fail("%s", text)
			if strings.Contains(text, "read-only") {
				fmt.Fprintln(os.Stderr, dim("Run `otto login` again and tick \"Allow creating, editing and deleting\"."))
			}
		}
		return 1
	}
	if g.json {
		fmt.Println(text)
		return 0
	}
	printPretty(name, text)
	return 0
}

func printPretty(name, text string) {
	var body map[string]any
	if json.Unmarshal([]byte(text), &body) != nil {
		fmt.Println(text)
		return
	}
	full := name == "get-item" || name == "get-transfer"
	switch res, _ := body["result"].(string); res {
	case "saved":
		ok("Saved · %s", dim(fmt.Sprint(body["id"])))
	case "deleted":
		ok("Deleted · %s", dim(fmt.Sprint(body["id"])))
		return
	case "sent":
		ok("Sent to %v device(s).", body["devices"])
		return
	}
	var items []any
	if it, ok := body["items"].([]any); ok {
		items = it
	} else if it, ok := body["item"].(map[string]any); ok {
		items = []any{it}
	}
	if len(items) == 0 && body["result"] == nil {
		fmt.Println(dim("Nothing found."))
	}
	for i, x := range items {
		it, _ := x.(map[string]any)
		if full && i > 0 {
			fmt.Println()
		}
		printItem(it, full)
	}
	if n, ok := body["encrypted_notice"].(string); ok {
		warn("%s", n)
	}
}

func printItem(it map[string]any, full bool) {
	id := dim(fmt.Sprint(it["id"]))
	if txt, ok := it["text"].(string); ok { // a shared text
		from := fmt.Sprint(it["from"])
		if s, ok := it["source"].(string); ok && s != "" {
			from += " · " + s
		}
		when := fmt.Sprint(it["created_at"])
		if nr, _ := it["needs_reply"].(bool); nr {
			when += " · needs reply"
		}
		fmt.Printf("%s %s  %s\n", mint("⇄"), bold(from), dim(when))
		if full {
			fmt.Println(txt)
		} else {
			fmt.Println("  " + oneLine(txt, 100))
		}
		fmt.Println("  " + id)
		return
	}
	title := fmt.Sprint(it["title"])
	var head string
	if it["kind"] == "task" {
		box := "○"
		if d, _ := it["done"].(bool); d {
			box = mint("●")
		}
		head = box + " " + bold(title)
		if p, _ := it["priority"].(string); p == "urgent" {
			head += " " + red("urgent")
		}
		if d, _ := it["due_date"].(string); d != "" {
			if t, _ := it["due_time"].(string); t != "" {
				d += " " + t
			}
			head += "  " + yellow(d)
		}
	} else {
		head = mint("▪") + " " + bold(title)
		if p, _ := it["pinned"].(bool); p {
			head += " " + dim("📌")
		}
	}
	fmt.Println(head)
	b, _ := it["body"].(string)
	if full && b != "" {
		fmt.Println(b)
	} else if b != "" {
		fmt.Println("  " + dim(oneLine(b, 100)))
	}
	fmt.Println("  " + id)
}
