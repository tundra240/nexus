package nmapscan

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

const fixture = `<?xml version="1.0"?><!DOCTYPE nmaprun><nmaprun scanner="nmap" version="7.99"><host><status state="up"/><address addr="127.0.0.1" addrtype="ipv4"/><ports><extraports state="closed" count="3"/><port protocol="tcp" portid="80"><state state="open" reason="syn-ack"/><service name="http" method="table"/></port><port protocol="tcp" portid="443"><state state="filtered" reason="no-response"/></port></ports></host><runstats><finished exit="success" summary="Nmap done"/></runstats></nmaprun>`

func TestValidationAndArguments(t *testing.T) {
	for _, target := range []string{"localhost", "127.0.0.1", "::1", "example.com", " EXAMPLE.COM. "} {
		r, err := Validate(Request{target, "443,80,80,22-23"})
		if err != nil || r.Ports != "22-23,80,443" {
			t.Fatalf("%+v %v", r, err)
		}
	}
	for _, target := range []string{"", "--script=all", "example.com;calc", "192.168.0.0/24", "1.1.1.1 2.2.2.2", "https://example.com", "1.1.1.1:80", "224.0.0.1", "0.0.0.0", "fe80::1%eth0"} {
		if _, err := Validate(Request{target, "80"}); err == nil {
			t.Fatalf("accepted target %q", target)
		}
	}
	for _, ports := range []string{"0", "65536", "443-1", "80,,443", "-p 80", "80;calc", "U:53", "+80", "80-", "1-2-3"} {
		if _, err := NormalizePorts(ports); err == nil {
			t.Fatalf("accepted ports %q", ports)
		}
	}
	if ports, err := NormalizePorts("1-65535"); err != nil || ports != "1-65535" {
		t.Fatal("full port range")
	}
	r, _ := Validate(Request{"::1", "80"})
	args := Arguments(r)
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-sT -Pn -n") || !strings.Contains(joined, "-oX - -6 ::1") || args[len(args)-1] != "::1" {
		t.Fatalf("args %v", args)
	}
}
func TestXMLResults(t *testing.T) {
	r, err := ParseXML([]byte(fixture))
	if err != nil || len(r.Hosts) != 1 || len(r.Hosts[0].Ports) != 2 || r.Hosts[0].Ports[0].State != "open" || r.Hosts[0].Ports[1].State != "filtered" || r.Hosts[0].OtherPorts[0].Count != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, bad := range []string{"garbage", "<nmaprun>", strings.Replace(fixture, `scanner="nmap"`, `scanner="other"`, 1), strings.Replace(fixture, `portid="80"`, `portid="70000"`, 1), strings.Replace(fixture, `exit="success"`, `exit="error"`, 1)} {
		if _, err := ParseXML([]byte(bad)); err == nil {
			t.Fatal("bad XML accepted")
		}
	}
	timed := strings.Replace(fixture, "<host>", `<host timedout="true">`, 1)
	r, err = ParseXML([]byte(timed))
	if err != nil || !r.Hosts[0].TimedOut || len(r.Notes) == 0 {
		t.Fatal("timeout hidden")
	}
	r, err = ParseXML([]byte(`<nmaprun scanner="nmap"><runstats><finished exit="success"/></runstats></nmaprun>`))
	if err != nil || len(r.Notes) == 0 {
		t.Fatal("empty results treated as all closed")
	}
}
func TestRunnerFailuresAndShutdown(t *testing.T) {
	r := &Runner{find: func() (string, error) { return "", errors.New("not installed") }}
	if _, err := r.Scan(context.Background(), Request{"127.0.0.1", "80"}); err == nil {
		t.Fatal("missing dependency not reported")
	}
	started := make(chan struct{})
	finished := make(chan error, 1)
	r = &Runner{find: func() (string, error) { return "fake-nmap", nil }, execute: func(ctx context.Context, _ string, _ []string) ([]byte, []byte, error) {
		close(started)
		<-ctx.Done()
		return nil, nil, ctx.Err()
	}}
	go func() { _, err := r.Scan(context.Background(), Request{"127.0.0.1", "80"}); finished <- err }()
	<-started
	r.Close()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown %v", err)
	}
	if _, err := r.Scan(context.Background(), Request{"127.0.0.1", "80"}); err == nil {
		t.Fatal("closed runner started a child")
	}
}
func TestNmapHelperProcess(t *testing.T) {
	switch os.Getenv("NEXUS_NMAP_TEST_HELPER") {
	case "xml":
		fmt.Print(fixture)
		os.Exit(0)
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "fail":
		fmt.Fprint(os.Stderr, "permission denied")
		os.Exit(2)
	}
}
func TestChildExecutionAndCancellation(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-test.run=^TestNmapHelperProcess$"}
	t.Setenv("NEXUS_NMAP_TEST_HELPER", "xml")
	out, _, err := runProcess(context.Background(), exe, args)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ParseXML(out); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NEXUS_NMAP_TEST_HELPER", "fail")
	_, stderr, err := runProcess(context.Background(), exe, args)
	if err == nil || !strings.Contains(string(stderr), "permission denied") {
		t.Fatal("exit status/stderr lost")
	}
	t.Setenv("NEXUS_NMAP_TEST_HELPER", "sleep")
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err = runProcess(ctx, exe, args)
	if err == nil || time.Since(start) > 5*time.Second {
		t.Fatal("child did not terminate promptly")
	}
	b := &cappedBuffer{limit: 3}
	if _, err = b.Write([]byte("long")); err == nil || b.Len() != 0 {
		t.Fatal("unbounded output")
	}
}

// Opt-in: scans only the temporary loopback listener created by this test.
func TestLiveLoopback(t *testing.T) {
	if os.Getenv("NEXUS_TEST_NMAP") != "1" {
		t.Skip("set NEXUS_TEST_NMAP=1 to test installed Nmap against a local listener")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	r := New()
	defer r.Close()
	report, err := r.Scan(context.Background(), Request{"127.0.0.1", strconv.Itoa(port)})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range report.Hosts {
		for _, p := range h.Ports {
			if p.Number == port && p.State == "open" {
				return
			}
		}
	}
	t.Fatalf("listener not detected: %+v", report)
}
