package projecthandler

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAngularSelectsFilesAndAppliesArtifactRules(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "dist")
	if err := os.MkdirAll(filepath.Join(out, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"index.html": "html", "assets/app.js": "js", "assets/app.js.map": "map"} {
		if err := os.WriteFile(filepath.Join(out, filepath.FromSlash(name)), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := (Angular{}).Prepare(context.Background(), Project{LocalPath: root, OutputRelPath: "dist", ArtifactRulesJSON: `{"include":["*.html","assets/*.js","assets/*.map"],"exclude":["assets/*.map"]}`}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d artifacts: %+v", len(got), got)
	}
}

func TestHandlerRejectsEmptyOutputAndEscapingOutput(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dist"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := (DotNet{}).Prepare(context.Background(), Project{LocalPath: root, OutputRelPath: "dist"}, nil); err == nil {
		t.Fatal("empty output was accepted")
	}
	if _, err := (Angular{}).Prepare(context.Background(), Project{LocalPath: root, OutputRelPath: "../outside"}, nil); err == nil {
		t.Fatal("escaping output was accepted")
	}
}

func TestBuildLogsAreForwarded(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dist"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dist", "app.dll"), []byte("app"), 0600); err != nil {
		t.Fatal(err)
	}
	var lines []string
	_, err := (DotNet{}).Prepare(context.Background(), Project{LocalPath: root, BuildCommand: "echo build-log", OutputRelPath: "dist"}, func(stream, line string) { lines = append(lines, stream+":"+line) })
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) == 0 {
		t.Fatal("expected build output to be forwarded")
	}
}

func TestLineWriterBoundsOversizedLines(t *testing.T) {
	var lines []string
	w := lineWriter{stream: "stdout", log: func(_ string, line string) { lines = append(lines, line) }}
	prefix := strings.Repeat("x", maxBuildLogLineBytes-1)
	for _, part := range []string{prefix + "é", strings.Repeat("x", maxBuildLogLineBytes*2), "\r\nnext\r", "\n\nunterminated"} {
		n, err := w.Write([]byte(part))
		if err != nil || n != len(part) {
			t.Fatalf("write accepted %d of %d bytes: %v", n, len(part), err)
		}
		if len(w.pending) > maxBuildLogLineBytes+1 {
			t.Fatalf("pending buffer grew to %d bytes", len(w.pending))
		}
	}
	w.flush()
	want := []string{prefix + " [line truncated]", "next", "", "unterminated"}
	if !slices.Equal(lines, want) {
		t.Fatalf("unexpected lines after truncation: got %d lines", len(lines))
	}
}

func TestLineWriterFlushesOversizedUnterminatedLine(t *testing.T) {
	var line string
	w := lineWriter{log: func(_, value string) { line = value }}
	w.Write([]byte(strings.Repeat("Z", maxBuildLogLineBytes+2)))
	w.flush()
	if line != strings.Repeat("Z", maxBuildLogLineBytes)+" [line truncated]" {
		t.Fatal("oversized final line was not truncated")
	}
}

func TestArtifactExcludeMatchesDirectoryContents(t *testing.T) {
	raw := `{"exclude":["assets\\","media","*.map"]}`
	excluded, err := ArtifactExcluder(raw)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := parseArtifactRules(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		rel  string
		want bool
	}{
		{"assets/img/icons/logo.svg", true},
		{"media/user/banner.jpg", true},
		{"media", true},
		{"main.js.map", true},
		{"assets-old/logo.svg", false},
		{"medialibrary/banner.jpg", false},
		{"index.html", false},
	} {
		got, err := excluded(tc.rel)
		upload, uploadErr := matchesRules(tc.rel, rules)
		if err != nil || uploadErr != nil || got != tc.want || upload == tc.want {
			t.Errorf("%s: excluded=%v, upload=%v, want excluded=%v, errors=%v/%v", tc.rel, got, upload, tc.want, err, uploadErr)
		}
	}
}

func TestKeepMatcher(t *testing.T) {
	keeps := func(raw, name string) bool {
		t.Helper()
		keep, err := KeepMatcher(raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err := keep(name)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, raw := range []string{"", "{}", `{"include":[],"exclude":[]}`, `{"keep":null}`} {
		for _, name := range []string{"start.sh", "License.config", "MyLicense.dat", "licenses/key.txt", "appsettings.Production.json", ".well-known/acme/x"} {
			if !keeps(raw, name) {
				t.Errorf("%s: %s is not kept by default", raw, name)
			}
		}
		for _, name := range []string{"old.dll", "runtimes/win-x64/native/a.dll", "js/build.sh"} {
			if keeps(raw, name) {
				t.Errorf("%s: %s is kept", raw, name)
			}
		}
	}
	if keeps(`{"keep":[]}`, "start.sh") {
		t.Error("an emptied list still protects files")
	}
	own := `{"keep":["/Tools/","data\\\\keys","**/*.pem"]}`
	for name, want := range map[string]bool{"tools/a/b.txt": true, "Data/Keys/1.xml": true, "a/b/c.PEM": true, "toolset.txt": false, "data/other": false} {
		if keeps(own, name) != want {
			t.Errorf("%s: kept=%v", name, !want)
		}
	}
	// A rule that cannot match must be refused, not leave its file unprotected.
	for _, rule := range []string{"", "/", ".", "../x", "C:/site/x", "a/[b"} {
		raw, _ := json.Marshal(map[string][]string{"keep": {rule}})
		if _, err := KeepMatcher(string(raw)); err == nil {
			t.Errorf("rule %q accepted", rule)
		}
	}
}

func TestFrontendShowsTheDefaultKeepList(t *testing.T) {
	raw, err := os.ReadFile("../../frontend/src/lib/projectRules.ts")
	if err != nil {
		t.Fatal(err)
	}
	want := "DEFAULT_KEEP = [\n  '" + strings.Join(DefaultKeep, "',\n  '") + "',\n];"
	if !strings.Contains(strings.ReplaceAll(string(raw), "\r", ""), want) {
		t.Fatal("DEFAULT_KEEP in projectRules.ts differs from DefaultKeep")
	}
}
