// Package projecthandler builds projects and selects publish artifacts.
package projecthandler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type Project struct{ Type, LocalPath, BuildCommand, OutputRelPath, ArtifactRulesJSON string }
type Artifact struct{ LocalPath, RelativePath string }
type LogFunc func(stream, line string)
type Handler interface {
	Prepare(context.Context, Project, LogFunc) ([]Artifact, error)
}
type Angular struct{}
type DotNet struct{}

func ForType(t string) (Handler, error) {
	switch strings.ToLower(t) {
	case "angular":
		return Angular{}, nil
	case "dotnet":
		return DotNet{}, nil
	default:
		return nil, fmt.Errorf("unsupported project type %q", t)
	}
}

func (Angular) Prepare(ctx context.Context, p Project, log LogFunc) ([]Artifact, error) {
	return prepare(ctx, p, log)
}
func (DotNet) Prepare(ctx context.Context, p Project, log LogFunc) ([]Artifact, error) {
	if p.LocalPath == "" {
		return nil, errors.New("project path is required")
	}
	resolved, err := resolveDotNet(p, log)
	if err != nil {
		return nil, err
	}
	artifacts, err := prepare(ctx, resolved, log)
	if err == nil && log != nil {
		logPublishSize(artifacts, log)
	}
	return artifacts, err
}

type artifactRules struct {
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
	// Keep is nil for projects saved before it existed; they get DefaultKeep.
	Keep *[]string `json:"keep"`
}

// DefaultKeep protects files that people commonly put on a server by hand.
// frontend/src/lib/projectRules.ts shows the same list for new projects.
var DefaultKeep = []string{
	"*.sh", "*.bat", "*.cmd", "*.ps1",
	"*license*", "*licence*", "*.lic",
	"*.config", "appsettings*.json", ".env*", ".htaccess", ".well-known",
}

func prepare(ctx context.Context, p Project, log LogFunc) ([]Artifact, error) {
	if p.LocalPath == "" {
		return nil, errors.New("project path is required")
	}
	root, err := filepath.Abs(p.LocalPath)
	if err != nil {
		return nil, err
	}
	if p.BuildCommand != "" {
		cmd, err := buildCommand(ctx, root, p.BuildCommand)
		if err != nil {
			return nil, err
		}
		streamLogs(cmd, log)
		runErr := cmd.Run()
		if w, ok := cmd.Stdout.(*lineWriter); ok {
			w.flush()
		}
		if w, ok := cmd.Stderr.(*lineWriter); ok {
			w.flush()
		}
		if runErr != nil {
			return nil, fmt.Errorf("build failed: %w", runErr)
		}
	}
	if p.OutputRelPath == "" {
		return nil, errors.New("output path is required")
	}
	output := filepath.Join(root, filepath.Clean(p.OutputRelPath))
	rel, err := filepath.Rel(root, output)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("output path escapes project root")
	}
	info, err := os.Stat(output)
	if err != nil {
		return nil, fmt.Errorf("publish/build output directory %s is unavailable: %w; check that the build command publishes to the configured output path relative to %s", output, err, root)
	}
	if !info.IsDir() {
		return nil, errors.New("output path must be a directory")
	}
	rules, err := parseArtifactRules(p.ArtifactRulesJSON)
	if err != nil {
		return nil, err
	}
	var artifacts []Artifact
	err = filepath.WalkDir(output, func(name string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		pathRel, err := filepath.Rel(output, name)
		if err != nil {
			return err
		}
		pathRel = filepath.ToSlash(pathRel)
		matches, err := matchesRules(pathRel, rules)
		if err != nil {
			return err
		}
		if matches {
			artifacts = append(artifacts, Artifact{name, pathRel})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(artifacts) == 0 {
		return nil, errors.New("build output contains no deployable files")
	}
	return artifacts, nil
}

func parseArtifactRules(raw string) (artifactRules, error) {
	var rules artifactRules
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &rules); err != nil {
			return rules, fmt.Errorf("parse artifact rules: %w", err)
		}
	}
	return rules, nil
}

// ArtifactExcluder uses the same exclusion rules for remote and local paths.
func ArtifactExcluder(raw string) (func(string) (bool, error), error) {
	rules, err := parseArtifactRules(raw)
	return rules.excludes, err
}

// KeepMatcher tells which server files a deployment must never delete. Unlike the
// exclude rules it does not stop a build from updating them. To rather protect
// too much than too little, it ignores upper and lower case, and a rule that
// matches a folder covers everything in it.
func KeepMatcher(raw string) (func(string) (bool, error), error) {
	rules, err := parseArtifactRules(raw)
	if err != nil {
		return nil, err
	}
	keep := DefaultKeep
	if rules.Keep != nil {
		keep = *rules.Keep
	}
	patterns := make([]string, 0, len(keep))
	for _, rule := range keep {
		pattern := path.Clean(strings.Trim(strings.ReplaceAll(strings.TrimSpace(rule), "\\", "/"), "/"))
		// A rule that can never match would leave its file unprotected without notice.
		if pattern == "." || pattern == ".." || strings.HasPrefix(pattern, "../") || strings.Contains(pattern, ":") {
			return nil, fmt.Errorf("invalid rule %q for files to keep on the server: use a path inside the server folder", rule)
		}
		for _, segment := range strings.Split(pattern, "/") {
			if _, err := filepath.Match(segment, ""); err != nil {
				return nil, fmt.Errorf("invalid rule %q for files to keep on the server: %w", rule, err)
			}
		}
		patterns = append(patterns, strings.ToLower(pattern))
	}
	return func(name string) (bool, error) {
		for part := strings.ToLower(path.Clean(name)); part != "." && part != "/"; part = path.Dir(part) {
			for _, pattern := range patterns {
				if match, err := matchArtifactPattern(part, pattern); err != nil || match {
					return match, err
				}
			}
		}
		return false, nil
	}, nil
}

func (rules artifactRules) excludes(name string) (bool, error) {
	for _, pattern := range rules.Exclude {
		normalized := strings.ReplaceAll(pattern, "\\", "/")
		prefix := path.Clean(normalized)
		if !strings.ContainsAny(prefix, "*?[") && strings.HasPrefix(name, prefix+"/") {
			return true, nil
		}
		if strings.HasSuffix(normalized, "/") {
			normalized = prefix + "/**"
		}
		match, err := matchArtifactPattern(name, normalized)
		if err != nil {
			return false, fmt.Errorf("invalid artifact exclude pattern %q: %w", pattern, err)
		}
		if match {
			return true, nil
		}
	}
	return false, nil
}

func matchesRules(name string, rules artifactRules) (bool, error) {
	included := len(rules.Include) == 0
	for _, pattern := range rules.Include {
		match, err := matchArtifactPattern(name, pattern)
		if err != nil {
			return false, fmt.Errorf("invalid artifact include pattern %q: %w", pattern, err)
		}
		if match {
			included = true
		}
	}
	if !included {
		return false, nil
	}
	excluded, err := rules.excludes(name)
	return !excluded, err
}

// matchArtifactPattern supports ** as a whole path segment for recursive directory selection.
func matchArtifactPattern(name, pattern string) (bool, error) {
	nameParts := strings.Split(path.Clean(filepath.ToSlash(name)), "/")
	patternParts := strings.Split(path.Clean(strings.ReplaceAll(pattern, "\\", "/")), "/")
	var match func(int, int) (bool, error)
	match = func(i, j int) (bool, error) {
		if j == len(patternParts) {
			return i == len(nameParts), nil
		}
		if patternParts[j] == "**" {
			if ok, err := match(i, j+1); ok || err != nil {
				return ok, err
			}
			if i < len(nameParts) {
				return match(i+1, j)
			}
			return false, nil
		}
		if i >= len(nameParts) {
			return false, nil
		}
		segmentOK, err := filepath.Match(patternParts[j], nameParts[i])
		if err != nil || !segmentOK {
			return false, err
		}
		return match(i+1, j+1)
	}
	return match(0, 0)
}
func buildCommand(ctx context.Context, dir, command string) (*exec.Cmd, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd.exe", "/D", "/S", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", command)
	}
	cmd.Dir = dir
	stopWithChildren(cmd)
	// Stop waiting for output if a child survives and keeps the pipes open.
	cmd.WaitDelay = 5 * time.Second
	return cmd, nil
}
func streamLogs(cmd *exec.Cmd, log LogFunc) {
	if log == nil {
		return
	}
	var callbackMu sync.Mutex
	safeLog := func(stream, line string) { callbackMu.Lock(); defer callbackMu.Unlock(); log(stream, line) }
	cmd.Stdout = &lineWriter{stream: "stdout", log: safeLog}
	cmd.Stderr = &lineWriter{stream: "stderr", log: safeLog}
}

// Limit each log record so tools emitting an oversized line cannot grow the
// pending buffer indefinitely or flood the UI with fragments of one line.
const maxBuildLogLineBytes = 64 * 1024

type lineWriter struct {
	mu        sync.Mutex
	stream    string
	log       LogFunc
	pending   []byte
	truncated bool
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			w.appendLineBytes(p)
			break
		}
		w.appendLineBytes(p[:end])
		w.emitLine(true)
		p = p[end+1:]
	}
	return n, nil
}

func (w *lineWriter) appendLineBytes(p []byte) {
	// Allow an extra byte for a possible CR in a CRLF line ending.
	remaining := maxBuildLogLineBytes + 1 - len(w.pending)
	if len(p) > remaining {
		w.truncated = true
		p = p[:remaining]
	}
	w.pending = append(w.pending, p...)
}

func (w *lineWriter) emitLine(terminated bool) {
	line := w.pending
	if terminated && !w.truncated {
		line = bytes.TrimSuffix(line, []byte{'\r'})
	}
	if w.truncated || len(line) > maxBuildLogLineBytes {
		// Avoid cutting a UTF-8 rune at the limit. Invalid input bytes inside
		// the line are left to the log transport, as with ordinary lines.
		end := maxBuildLogLineBytes
		for end > 0 && !utf8.RuneStart(line[end]) {
			end--
		}
		w.log(w.stream, string(line[:end])+" [line truncated]")
	} else {
		w.log(w.stream, string(line))
	}
	w.pending = w.pending[:0]
	w.truncated = false
}

func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.pending) != 0 {
		w.emitLine(false)
	}
}
