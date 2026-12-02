package sessions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testdata/stepcode holds Step Code 0.1.8's own files (`step -p` in a
// sandbox HOME at a fake OpenAI-compatible server, the cwd renamed
// /work/step): "say ping" then "again" (-c) on a provider of the user's
// ("relay"), "via magpie" on magpie's entry ("magpie"), and "delegate this
// to a subagent", whose subagent tool ran Step's explore agent, which wrote
// a session of its own beside it (subagent-<uuid>, origin "subagent").
const (
	stepPing  = "01a2350a-7aee-7f8e-96a3-d5d11eb19dd9"
	stepViaUs = "01a2350a-9234-72d0-97c4-0746927a73e8"
	stepLead  = "01a2350d-670c-7ac8-a9fa-aa3c056afd3c"
	stepChild = "subagent-fcb68009-54a7-434c-ba71-482ce704e8cc"
)

// stepcodeSetup puts the files in dir, a Step Code agent folder's
// sessions/--work-step--, or flat in it when flat.
func stepcodeSetup(t *testing.T, dir string, flat bool) {
	t.Helper()
	src, _ := filepath.Glob(filepath.Join("testdata", "stepcode", "sessions", "--work-step--", "*.jsonl"))
	if len(src) != 4 {
		t.Fatalf("stepcode testdata: %v", src)
	}
	if !flat {
		dir = filepath.Join(dir, "sessions", "--work-step--")
	}
	os.MkdirAll(dir, 0o755)
	old := time.Now().Add(-24 * time.Hour)
	for _, from := range src {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, filepath.Base(from))
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, old, old)
	}
	Reset()
}

func TestStepCodeSessions(t *testing.T) {
	manageSetup(t)
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".stepcode", "agent")
	if StepCodeDir() != dir {
		t.Fatalf("StepCodeDir %q, want %q", StepCodeDir(), dir)
	}
	stepcodeSetup(t, dir, false)

	ss := List(0)
	ids := map[string]bool{}
	for _, s := range ss {
		if s.Agent == "stepcode" {
			ids[s.ID] = true
		}
		if s.Agent == "pi" {
			t.Fatalf("a Step Code session listed as Pi's: %+v", s)
		}
	}
	// the subagent's file is its lead's session's, not one of its own
	if len(ids) != 3 || !ids[stepPing] || !ids[stepViaUs] || !ids[stepLead] {
		t.Fatalf("Step Code sessions %v, want the three a user started", ids)
	}
	p := find(t, ss, "stepcode", stepPing)
	if p.Cwd != "/work/step" || p.Title != "say ping" || p.Resume == "" || !strings.Contains(p.Resume, "step --session "+stepPing) {
		t.Fatalf("stepcode: %+v", p)
	}
	if p.Tokens != (Tokens{Input: 403, Output: 63, CacheRead: 2000}) {
		t.Fatalf("its tokens: %+v", p.Tokens)
	}
	if l := find(t, ss, "stepcode", stepLead); l.Title != "delegate this to a subagent" {
		t.Fatalf("the lead: %+v", l)
	}

	if !HasTranscript("stepcode") {
		t.Fatal("no transcript for Step Code")
	}
	tr, err := TranscriptOf(p)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, x := range tr.Parts {
		if x.Role == "user" && x.Kind == "text" {
			said = append(said, x.Text)
		}
	}
	if strings.Join(said, "|") != "say ping|again" {
		t.Fatalf("prompts %q in %+v", said, tr.Parts)
	}

	// its calls are Step Code's on the Usage page, the subagent's in the
	// session it ran for, and the one through magpie the gateway's
	type key struct {
		session string
		tokens  Tokens
	}
	got := map[key]int{}
	for _, c := range Calls(time.Time{}) {
		if c.Agent != "stepcode" {
			if c.Agent == "pi" {
				t.Errorf("a Step Code call counted as Pi's: %+v", c)
			}
			continue
		}
		if c.Upstream != "relay" || c.Model != "fake-model" {
			t.Errorf("a call through magpie, or on another model: %+v", c)
		}
		got[key{c.Session, c.Tokens}]++
	}
	want := map[key]int{
		{stepPing, Tokens{Input: 201, Output: 31, CacheRead: 1000}}: 1,
		{stepPing, Tokens{Input: 202, Output: 32, CacheRead: 1000}}: 1,
		{stepLead, Tokens{Input: 301, Output: 41, CacheRead: 1000}}: 1,
		{stepLead, Tokens{Input: 302, Output: 42, CacheRead: 1000}}: 1, // the subagent's
		{stepLead, Tokens{Input: 303, Output: 43, CacheRead: 1000}}: 1,
	}
	if len(got) != len(want) {
		t.Fatalf("Step Code's calls %v, want %v", got, want)
	}
	for k, n := range want {
		if got[k] != n {
			t.Fatalf("Step Code's calls %v, want %v", got, want)
		}
	}

	found := false
	for _, d := range Dirs() {
		found = found || d == dir
	}
	if !found {
		t.Fatalf("Step Code's folder not among %v", Dirs())
	}
	if !Deletable("stepcode") {
		t.Fatal("Step Code's sessions not deletable")
	}
}

// Step Code's own variables move its folder: STEP_CODING_AGENT_DIR is the
// agent folder itself, STEPCODE_CONFIG_DIR names the one in the home, and
// STEP_CODING_AGENT_SESSION_DIR keeps the sessions flat in a folder of
// their own.
func TestStepCodeFolders(t *testing.T) {
	manageSetup(t)
	home, _ := os.UserHomeDir()
	t.Setenv("STEPCODE_CONFIG_DIR", ".step-work")
	if d := StepCodeDir(); d != filepath.Join(home, ".step-work", "agent") {
		t.Fatalf("under STEPCODE_CONFIG_DIR: %q", d)
	}
	agentDir := filepath.Join(t.TempDir(), "step-agent")
	t.Setenv("STEP_CODING_AGENT_DIR", agentDir)
	if d := StepCodeDir(); d != agentDir {
		t.Fatalf("under STEP_CODING_AGENT_DIR: %q", d)
	}
	stepcodeSetup(t, agentDir, false)
	if n := len(stepcodeFiles()); n != 4 {
		t.Fatalf("%d files under STEP_CODING_AGENT_DIR, want 4", n)
	}

	flat := filepath.Join(t.TempDir(), "step-sessions")
	t.Setenv("STEP_CODING_AGENT_DIR", filepath.Join(t.TempDir(), "empty"))
	t.Setenv("STEP_CODING_AGENT_SESSION_DIR", flat)
	stepcodeSetup(t, flat, true)
	ss := List(0)
	if s := find(t, ss, "stepcode", stepPing); s.Title != "say ping" {
		t.Fatalf("under STEP_CODING_AGENT_SESSION_DIR: %+v", s)
	}
	n := 0
	for _, c := range Calls(time.Time{}) {
		if c.Agent == "stepcode" {
			n++
		}
	}
	if n != 5 {
		t.Fatalf("%d Step Code calls under STEP_CODING_AGENT_SESSION_DIR, want 5", n)
	}
}

// A Step Code call says what it was asked and what it said, read from its
// file from the reply before it to its own (ContentOf, piContent): a tool's
// result is the input of the call that ran it, and the subagent's call,
// counted in its lead's session, is read from the subagent's own file.
func TestStepCodeCallContent(t *testing.T) {
	manageSetup(t)
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".stepcode", "agent")
	stepcodeSetup(t, dir, false)
	if !HasContent("stepcode") {
		t.Fatal("Step Code's requests can't say what was said in them")
	}

	var ping, lead, child, tool Call
	for _, c := range Calls(time.Time{}) {
		if c.Agent != "stepcode" {
			continue
		}
		if c.File == "" || (c.From != 0 && c.To <= c.From) {
			t.Fatalf("a Step Code call has no place in its file: %+v", c)
		}
		switch {
		case c.Tokens.Input == 202:
			ping = c
		case c.Tokens.Input == 303:
			lead = c
		case c.Tokens.Input == 302:
			child = c
		case c.Tokens.Input == 301:
			tool = c
		}
	}
	if ping.File == "" || lead.File == "" || child.File == "" || tool.File == "" {
		t.Fatalf("calls not read: ping=%+v lead=%+v child=%+v tool=%+v", ping, lead, child, tool)
	}
	if child.Session != stepLead || !strings.Contains(child.File, stepChild) {
		t.Fatalf("the subagent's call is not its lead's, from its own file: %+v", child)
	}

	want := []struct {
		name string
		call Call
		in   string
		out  string
	}{
		{"the second ask", ping, "again", "PONG 2"},
		{"the lead's own reply", lead, "PONG 2", "PONG 3"},
		{"the subagent's reply", child, "child task: say hi", "PONG 2"},
	}
	for _, w := range want {
		content, err := ContentOf(w.call)
		if err != nil {
			t.Fatalf("%s: %v", w.name, err)
		}
		if got := callPartsText(content.Input); !strings.Contains(got, w.in) {
			t.Errorf("%s: input %q, want %q", w.name, got, w.in)
		}
		if got := callPartsText(content.Output); !strings.Contains(got, w.out) {
			t.Errorf("%s: output %q, want %q", w.name, got, w.out)
		}
	}
	content, err := ContentOf(tool)
	if err != nil {
		t.Fatal(err)
	}
	used := false
	for _, p := range content.Output {
		if p.Kind == "tool_use" && p.Name == "subagent" && strings.Contains(p.Text, "child task: say hi") {
			used = true
		}
	}
	if !used {
		t.Fatalf("the subagent tool call is not in its call's output: %+v", content.Output)
	}

	// the Requests page finds a local call by its session and time
	found, ok := FindCall(ping.Session, ping.Time.Add(-72*time.Hour), ping.Time.Add(time.Second), ping.Time)
	if !ok || found.Tokens != ping.Tokens || found.File != ping.File {
		t.Fatalf("a Step Code call not found by its session and time: %+v, %v", found, ok)
	}
	if text := callPartsText(mustContent(t, found).Input); !strings.Contains(text, "again") {
		t.Fatalf("the call found says %q, want the second ask", text)
	}
}

func mustContent(t *testing.T, c Call) Content {
	t.Helper()
	content, err := ContentOf(c)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// A compaction's summary is what the next call was given in place of the
// history: the call reads from the summary's own line, so it says the
// summary and the new ask, not the conversation compacted away.
func TestStepCodeCompactionKeepsSummary(t *testing.T) {
	manageSetup(t)
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".stepcode", "agent", "sessions", "--work-step--")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"type":"session","version":3,"id":"compaction","timestamp":"2026-12-02T05:00:00.000Z","cwd":"/work/step"}`,
		`{"type":"model_change","id":"m0","provider":"relay","modelId":"fake-model"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-02T05:00:01.000Z","message":{"role":"user","content":[{"type":"text","text":"OLDHISTORY"}]}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-02T05:00:02.000Z","message":{"role":"assistant","provider":"relay","model":"fake-model","content":[{"type":"text","text":"old reply"}],"usage":{"input":10,"output":1}}}`,
		`{"type":"compaction","id":"c1","timestamp":"2026-12-02T05:00:03.000Z","summary":"summary of what came before","usage":{"input":11,"output":2}}`,
		`{"type":"message","id":"u2","timestamp":"2026-12-02T05:00:04.000Z","message":{"role":"user","content":[{"type":"text","text":"new ask"}]}}`,
		`{"type":"message","id":"a2","timestamp":"2026-12-02T05:00:05.000Z","message":{"role":"assistant","provider":"relay","model":"fake-model","content":[{"type":"text","text":"new reply"}],"usage":{"input":12,"output":3}}}`,
	}
	writeLines(t, filepath.Join(dir, "2026-12-02T05-00-00-000Z_compaction.jsonl"), lines...)
	Reset()
	var next Call
	for _, c := range Calls(time.Time{}) {
		if c.Agent == "stepcode" && c.Tokens.Input == 12 {
			next = c
		}
	}
	if next.File == "" {
		t.Fatal("the call after the compaction not read")
	}
	content := mustContent(t, next)
	got := callPartsText(content.Input)
	if !strings.Contains(got, "summary of what came before") || !strings.Contains(got, "new ask") {
		t.Fatalf("the call after the compaction was given %q", got)
	}
	if strings.Contains(got, "OLDHISTORY") || strings.Contains(got, "old reply") {
		t.Fatalf("the compacted conversation is in the call's input: %q", got)
	}
	if out := callPartsText(content.Output); !strings.Contains(out, "new reply") {
		t.Fatalf("the call after the compaction said %q", out)
	}
}

// A reply left by a retry's failed turn, with no usage, is not this call's:
// the call's content is the reply its own message names (piCall's Msg).
func TestStepCodeRetryLeavesItsOwnReply(t *testing.T) {
	manageSetup(t)
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".stepcode", "agent", "sessions", "--work-step--")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"type":"session","version":3,"id":"retry","timestamp":"2026-12-02T06:00:00.000Z","cwd":"/work/step"}`,
		`{"type":"model_change","id":"m0","provider":"relay","modelId":"fake-model"}`,
		`{"type":"message","id":"u1","timestamp":"2026-12-02T06:00:01.000Z","message":{"role":"user","content":[{"type":"text","text":"ask"}]}}`,
		`{"type":"message","id":"f1","timestamp":"2026-12-02T06:00:02.000Z","message":{"role":"assistant","provider":"relay","model":"fake-model","content":[{"type":"text","text":"failed reply"}],"stopReason":"error"}}`,
		`{"type":"message","id":"a1","timestamp":"2026-12-02T06:00:03.000Z","message":{"role":"assistant","provider":"relay","model":"fake-model","content":[{"type":"text","text":"real reply"}],"usage":{"input":10,"output":1}}}`,
	}
	writeLines(t, filepath.Join(dir, "2026-12-02T06-00-00-000Z_retry.jsonl"), lines...)
	Reset()
	var call Call
	for _, c := range Calls(time.Time{}) {
		if c.Agent == "stepcode" {
			call = c
		}
	}
	if call.Msg == "" {
		t.Fatalf("the call read: %+v", call)
	}
	out := callPartsText(mustContent(t, call).Output)
	if !strings.Contains(out, "real reply") || strings.Contains(out, "failed reply") {
		t.Fatalf("the call said %q", out)
	}
}

// A call read on after magpie restarted keeps where it is in the file: the
// carry's last end is in the call shard, so the new call's content begins
// where the reply before it ended, not at the file's start.
func TestStepCodeCallPositionsKept(t *testing.T) {
	manageSetup(t)
	home, _ := os.UserHomeDir()
	stepcodeSetup(t, filepath.Join(home, ".stepcode", "agent"), false)
	var before Call
	for _, c := range Calls(time.Time{}) {
		if c.Agent == "stepcode" && c.Tokens.Input == 303 {
			before = c
		}
	}
	if before.File == "" || before.To == 0 {
		t.Fatalf("the lead's call has no place: %+v", before)
	}
	line := `{"type":"message","id":"next","parentId":null,"timestamp":"2026-12-02T04:41:00.000Z","message":{"role":"assistant","provider":"relay","model":"fake-model","content":[{"type":"text","text":"PONG 4"}],"usage":{"input":304,"output":44,"cacheRead":1000}}}`
	appendText(t, before.File, line+"\n")
	resetCalls()
	var after Call
	for _, c := range Calls(time.Time{}) {
		if c.Agent == "stepcode" && c.Tokens.Input == 304 {
			after = c
		}
	}
	if after.File != before.File || after.From != before.To || after.To <= after.From {
		t.Fatalf("the call read on starts at %d..%d, want %d..: %+v", after.From, after.To, before.To, after)
	}
	content := mustContent(t, after)
	if len(content.Input) != 0 || callPartsText(content.Output) != "PONG 4\n" {
		t.Fatalf("the call read on says %+v", content)
	}
}

// callPartsText is a content's parts' text, in order.
func callPartsText(ps []Part) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.Text)
		b.WriteString("\n")
	}
	return b.String()
}

// A child agent's session with no lead named in its header (one Step
// wrote before the header said) is a session of its own, its calls
// counted still.
func TestStepCodeChildWithNoLead(t *testing.T) {
	manageSetup(t)
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".stepcode", "agent")
	stepcodeSetup(t, dir, false)
	p := filepath.Join(dir, "sessions", "--work-step--", "2026-12-02T04-40-03-661Z_"+stepChild+".jsonl")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	head := `,"origin":"subagent","parentSessionId":"` + stepLead + `","parentToolCallId":"call_sub1"`
	if !strings.Contains(string(b), head) {
		t.Fatalf("no lead in the header: %.300s", b)
	}
	b = []byte(strings.Replace(string(b), head, "", 1))
	os.WriteFile(p, b, 0o600)
	Reset()
	stepcodeLeads.Delete(p)
	find(t, List(0), "stepcode", stepChild)
}
