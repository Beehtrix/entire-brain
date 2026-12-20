//go:build probe322

// Temporary probe for issue #322's seed leftover: does an npm .cmd shim on
// Windows deliver seed's multi-line prompt intact? Runs only with
// -tags probe322 on a Windows runner that has the fake agents from
// scripts/probe-322/fake-agent installed with `npm install -g`.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type probe322Record struct {
	Name                    string   `json:"name"`
	Argv                    []string `json:"argv"`
	Stdin                   string   `json:"stdin"`
	SystemPromptFileContent *string  `json:"system_prompt_file_content"`
	SystemPromptFileError   string   `json:"system_prompt_file_error"`
}

func probe322ReceivedPrompt(rec probe322Record) (string, string) {
	if rec.SystemPromptFileContent != nil {
		return *rec.SystemPromptFileContent, "--system-prompt-file"
	}
	for i := 0; i+1 < len(rec.Argv); i++ {
		if rec.Argv[i] == "--system-prompt" {
			return rec.Argv[i+1], "--system-prompt argv"
		}
	}
	if n := len(rec.Argv); n > 0 {
		if rec.Argv[n-1] == "-" {
			prompt, _, _ := strings.Cut(rec.Stdin, "\n\n<stdin>\n")
			return prompt, "stdin"
		}
		return rec.Argv[n-1], "positional argv"
	}
	return "", "none"
}

func probe322Escape(s string) string {
	s = strings.ReplaceAll(s, "%", "%25")
	s = strings.ReplaceAll(s, "\r", "%0D")
	return strings.ReplaceAll(s, "\n", "%0A")
}

func probe322Report(t *testing.T, name, want string, out string, runErr error, extra string) {
	t.Helper()
	data, err := os.ReadFile(out)
	if err != nil {
		msg := fmt.Sprintf("case=%s reached_agent=false run_err=%v %s", name, runErr, extra)
		fmt.Printf("::notice title=probe322 %s::%s\n", name, probe322Escape(msg))
		return
	}
	var rec probe322Record
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("parse %s: %v", out, err)
	}
	got, channel := probe322ReceivedPrompt(rec)
	prefix := got
	if len(prefix) > 160 {
		prefix = prefix[:160]
	}
	tail := ""
	if len(got) > 80 {
		tail = got[len(got)-80:]
	}
	msg := fmt.Sprintf("case=%s intact=%t channel=%s got_len=%d want_len=%d newlines_got=%d newlines_want=%d argc=%d run_err=%v stdin_has_packet=%t\nGOT PREFIX: %s\nGOT TAIL: %s\n%s",
		name, got == want, channel, len(got), len(want), strings.Count(got, "\n"), strings.Count(want, "\n"), len(rec.Argv), runErr,
		strings.Contains(rec.Stdin, `"schema_version":1`), prefix, tail, extra)
	fmt.Printf("::notice title=probe322 %s::%s\n", name, probe322Escape(msg))
	t.Logf("%s:\n%s", name, msg)
}

func TestProbe322SeedPromptThroughNpmShims(t *testing.T) {
	if runtime.GOOS != "windows" && os.Getenv("PROBE322_FORCE") == "" {
		t.Skip("probe needs cmd.exe")
	}
	for _, name := range []string{"claude", "codex"} {
		path, err := exec.LookPath(name)
		fmt.Printf("::notice title=probe322 lookpath %s::%s err=%v\n", name, probe322Escape(path), err)
	}
	outDir := t.TempDir()
	want := seedAgentPrompt("quick")
	input := []byte(`{"schema_version":1,"phase":"quick","repo":{"key":"probe"}}`)

	// The real seed path, exactly as `brain refresh seed --agent ...` runs it.
	for _, agent := range []string{"claude-code", "codex"} {
		out := filepath.Join(outDir, agent+".json")
		t.Setenv("PROBE322_OUT", out)
		phase, _, err := runSeedAgentPhase(context.Background(), t.TempDir(), t.TempDir(), seedCommandOptions{agent: agent}, "quick", 2*time.Minute, input, []string{"quick-overview.md"})
		probe322Report(t, "seed/"+agent, want, out, err, fmt.Sprintf("phase_status=%s warnings=%q", phase.Status, phase.Warnings))
	}

	// Controls through the same claude shim: is it the newline, the quotes, or both?
	controls := []struct{ name, prompt string }{
		{"control/one-line-same-text", strings.ReplaceAll(want, "\n", " ")},
		{"control/two-plain-lines", "first line\nsecond line"},
	}
	for _, c := range controls {
		out := filepath.Join(outDir, strings.ReplaceAll(c.name, "/", "_")+".json")
		t.Setenv("PROBE322_OUT", out)
		cmd := exec.Command("claude", "--print", "--system-prompt", c.prompt)
		cmd.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		_, err := cmd.Output()
		probe322Report(t, c.name, c.prompt, out, err, "stderr="+strings.TrimSpace(stderr.String()))
	}
}
