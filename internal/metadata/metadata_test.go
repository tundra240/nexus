package metadata

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sampleFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "photo space.jpg")
	if err := os.WriteFile(p, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestValidationAndArguments(t *testing.T) {
	file := sampleFile(t)
	path, err := Validate(`"` + file + `"`)
	if err != nil || path != file {
		t.Fatal(path, err)
	}
	for _, path := range []string{"", t.TempDir(), file + "missing"} {
		if _, err := Validate(path); err == nil {
			t.Fatal("accepted", path)
		}
	}
	args := Arguments(file)
	if !reflect.DeepEqual(args, []string{"-config", "", "-json", "-G1:4", "-a", "-s", "-charset", "filename=UTF8", "--", file}) {
		t.Fatal(args)
	}
}
func TestParseAndExport(t *testing.T) {
	r, err := Parse([]byte(`[{"SourceFile":"test.jpg","IFD0:Make":"Camera","GPS:GPSLatitude":"51 deg","XMP:Subject":["one","two"],"ExifTool:Warning":"test warning","XMP:Comment":"\u001b[31mred\nline"}]`))
	if err != nil || len(r.Tags) != 4 || len(r.Warnings) != 1 {
		t.Fatal(r, err)
	}
	for _, tag := range r.Tags {
		if strings.ContainsAny(tag.Value, "\x1b\n\r") {
			t.Fatal("unsafe value")
		}
	}
	lines := r.Lines("gps")
	if len(lines) != 2 || !strings.Contains(lines[1], "GPSLatitude") {
		t.Fatal(lines)
	}
	dir := t.TempDir()
	for _, format := range []string{"json", "txt"} {
		p, err := Export(r, dir, format)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(p)
		if !strings.Contains(string(data), "GPSLatitude") {
			t.Fatal(string(data))
		}
		p2, err := Export(r, dir, format)
		if err != nil || p == p2 {
			t.Fatal("export overwrote report")
		}
	}
}
func TestMalformedEmptyAndErrors(t *testing.T) {
	for _, data := range []string{"broken", "[]", "[{},{}]", `[{"ExifTool:Error":"unsupported file"}]`} {
		if _, err := Parse([]byte(data)); err == nil {
			t.Fatal("accepted", data)
		}
	}
	r, err := Parse([]byte(`[{"SourceFile":"empty.jpg"}]`))
	if err != nil || len(r.Tags) != 0 {
		t.Fatal(r, err)
	}
	b := &limitedBuffer{limit: 3}
	if _, err := b.Write([]byte("1234")); err == nil || b.Len() != 0 {
		t.Fatal("output unbounded")
	}
}
func TestRunnerReadAndFailures(t *testing.T) {
	file := sampleFile(t)
	r := New()
	defer r.Close()
	r.find = func() (string, error) { return "fixture", nil }
	r.execute = func(_ context.Context, _ string, args []string) ([]byte, []byte, error) {
		if args[len(args)-1] != file {
			t.Fatal(args)
		}
		return []byte(`[{"File:FileType":"JPEG"}]`), nil, nil
	}
	report, err := r.Read(context.Background(), file)
	if err != nil || report.File != file || len(report.Tags) != 1 {
		t.Fatal(report, err)
	}
	data, _ := os.ReadFile(file)
	if string(data) != "fixture" {
		t.Fatal("source changed")
	}
	r.find = func() (string, error) { return "", errors.New("missing executable") }
	if _, err := r.Read(context.Background(), file); err == nil {
		t.Fatal("missing executable ignored")
	}
}
func TestCloseCancelsAndWaits(t *testing.T) {
	r := New()
	r.find = func() (string, error) { return "fixture", nil }
	started := make(chan struct{})
	finished := make(chan error, 1)
	r.execute = func(ctx context.Context, _ string, _ []string) ([]byte, []byte, error) {
		close(started)
		<-ctx.Done()
		return nil, nil, ctx.Err()
	}
	file := sampleFile(t)
	go func() { _, err := r.Read(context.Background(), file); finished <- err }()
	<-started
	done := make(chan struct{})
	go func() { r.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("close blocked")
	}
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := r.Read(context.Background(), file); err == nil {
		t.Fatal("read after close")
	}
}
func TestRealExifTool(t *testing.T) {
	if os.Getenv("NEXUS_TEST_EXIFTOOL") != "1" {
		t.Skip("opt-in real ExifTool smoke test")
	}
	// A minimal local PDF with an author metadata field; no network or personal files.
	file := filepath.Join(t.TempDir(), "fixture.pdf")
	data := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n2 0 obj\n<< /Author (Nexus Test) >>\nendobj\ntrailer\n<< /Root 1 0 R /Info 2 0 R >>\n%%EOF\n")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	r := New()
	defer r.Close()
	report, err := r.Read(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(report.Lines("author"), "\n"), "Nexus Test") {
		t.Fatal(report)
	}
	after, _ := os.ReadFile(file)
	if string(after) != string(data) {
		t.Fatal("file changed")
	}
}
