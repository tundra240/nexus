// Package metadata reads local file metadata with ExifTool. It never writes tags.
package metadata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"tuiapp/internal/rdap"
)

type Tag struct {
	Group string `json:"group"`
	Name  string `json:"name"`
	Value string `json:"value"`
}
type Report struct {
	File      string    `json:"file"`
	Retrieved time.Time `json:"retrieved_at"`
	Tags      []Tag     `json:"tags"`
	Warnings  []string  `json:"warnings,omitempty"`
}

func Validate(input string) (string, error) {
	input = strings.TrimSpace(input)
	if len(input) >= 2 && input[0] == '"' && input[len(input)-1] == '"' {
		input = input[1 : len(input)-1]
	}
	if input == "" {
		return "", errors.New("Choose a local file or paste its path")
	}
	path, err := filepath.Abs(input)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("open file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("Choose one regular file, not a directory or device")
	}
	return path, nil
}
func FindExecutable() (string, error) {
	if value := os.Getenv("NEXUS_EXIFTOOL_PATH"); value != "" {
		path, err := exec.LookPath(value)
		if err != nil {
			return "", errors.New("NEXUS_EXIFTOOL_PATH must point to exiftool.exe")
		}
		return path, nil
	}
	if path, err := exec.LookPath("exiftool"); err == nil {
		return path, nil
	}
	roots := []string{"tools", filepath.Join(os.Getenv("ProgramFiles"), "ExifTool")}
	if executable, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Join(filepath.Dir(executable), "tools"), filepath.Join(filepath.Dir(executable), "..", "tools"))
	}
	for _, root := range roots {
		for _, name := range []string{"exiftool.exe", filepath.Join("exiftool", "exiftool.exe")} {
			path := filepath.Join(root, name)
			if stat, err := os.Stat(path); err == nil && stat.Mode().IsRegular() {
				return filepath.Abs(path)
			}
		}
	}
	return "", errors.New("ExifTool not found. Install it in tools/exiftool or set NEXUS_EXIFTOOL_PATH; see README")
}

// Disable per-user Perl config loading; all options are fixed and read-only.
func Arguments(path string) []string {
	return []string{"-config", "", "-json", "-G1:4", "-a", "-s", "-charset", "filename=UTF8", "--", path}
}

type Runner struct {
	mu      sync.Mutex
	closed  bool
	next    uint64
	active  map[uint64]context.CancelFunc
	wg      sync.WaitGroup
	find    func() (string, error)
	execute func(context.Context, string, []string) ([]byte, []byte, error)
}

func New() *Runner {
	return &Runner{find: FindExecutable, execute: runProcess, active: make(map[uint64]context.CancelFunc)}
}
func (r *Runner) Available() (string, error) { return r.find() }
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	for _, cancel := range r.active {
		cancel()
	}
	r.mu.Unlock()
	r.wg.Wait()
}
func (r *Runner) Read(parent context.Context, input string) (Report, error) {
	file, err := Validate(input)
	if err != nil {
		return Report{}, err
	}
	executable, err := r.find()
	if err != nil {
		return Report{}, err
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return Report{}, errors.New("Metadata runner is closed")
	}
	r.next++
	id := r.next
	r.active[id] = cancel
	r.wg.Add(1)
	r.mu.Unlock()
	defer func() { r.mu.Lock(); delete(r.active, id); r.mu.Unlock(); r.wg.Done() }()
	output, stderr, runErr := r.execute(ctx, executable, Arguments(file))
	if ctx.Err() != nil {
		return Report{}, ctx.Err()
	}
	report, parseErr := Parse(output)
	report.File = file
	report.Retrieved = time.Now().UTC()
	if len(stderr) > 0 {
		report.Warnings = append(report.Warnings, rdap.SafeText(string(stderr)))
	}
	if runErr != nil {
		detail := rdap.SafeText(string(stderr))
		if detail == "" {
			detail = runErr.Error()
		}
		return report, fmt.Errorf("ExifTool failed: %s", detail)
	}
	return report, parseErr
}
func Parse(data []byte) (Report, error) {
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(data, &entries); err != nil || len(entries) != 1 {
		return Report{}, errors.New("ExifTool returned invalid metadata JSON")
	}
	report := Report{}
	for key, raw := range entries[0] {
		if key == "SourceFile" {
			continue
		}
		var text string
		if json.Unmarshal(raw, &text) != nil {
			text = string(raw)
		}
		group, name := "File", key
		if i := strings.LastIndex(key, ":"); i >= 0 {
			group, name = key[:i], key[i+1:]
		}
		if name == "Error" {
			return Report{}, fmt.Errorf("ExifTool: %s", rdap.SafeText(text))
		}
		if name == "Warning" {
			report.Warnings = append(report.Warnings, rdap.SafeText(text))
			continue
		}
		report.Tags = append(report.Tags, Tag{rdap.SafeText(group), rdap.SafeText(name), rdap.SafeText(text)})
	}
	sort.Slice(report.Tags, func(i, j int) bool {
		a, b := report.Tags[i], report.Tags[j]
		if a.Group == b.Group {
			return a.Name < b.Name
		}
		return a.Group < b.Group
	})
	sort.Strings(report.Warnings)
	return report, nil
}

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("ExifTool output exceeded its size limit")
	}
	return b.Buffer.Write(p)
}
func runProcess(ctx context.Context, path string, args []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	hideWindow(cmd)
	cmd.WaitDelay = 2 * time.Second
	out, stderr := &limitedBuffer{limit: 8 << 20}, &limitedBuffer{limit: 64 << 10}
	cmd.Stdout = out
	cmd.Stderr = stderr
	err := cmd.Run()
	return out.Bytes(), stderr.Bytes(), err
}
func (r Report) Lines(query string) []string {
	query = strings.ToLower(query)
	var lines []string
	group := ""
	for _, tag := range r.Tags {
		if !strings.Contains(strings.ToLower(tag.Group+" "+tag.Name+" "+tag.Value), query) {
			continue
		}
		if tag.Group != group {
			group = tag.Group
			lines = append(lines, "["+group+"]")
		}
		lines = append(lines, tag.Name+": "+tag.Value)
	}
	if len(lines) == 0 {
		lines = append(lines, "No matching metadata tags.")
	}
	return lines
}
func Export(r Report, dir, format string) (path string, err error) {
	if format != "json" && format != "txt" {
		return "", errors.New("Choose json or txt")
	}
	var data []byte
	if format == "json" {
		data, err = json.MarshalIndent(r, "", "  ")
		if err != nil {
			return "", err
		}
	} else {
		data = []byte("NEXUS / Metadata Intelligence\nFile: " + rdap.SafeText(r.File) + "\nRetrieved: " + r.Retrieved.Format(time.RFC3339) + "\n" + strings.Join(r.Warnings, "\n") + "\n" + strings.Join(r.Lines(""), "\n"))
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "metadata-*."+format)
	if err != nil {
		return "", err
	}
	path = f.Name()
	defer func() {
		if err != nil {
			os.Remove(path)
		}
	}()
	_, err = io.Copy(f, bytes.NewReader(append(data, '\n')))
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	return path, err
}
