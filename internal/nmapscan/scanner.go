// Package nmapscan runs bounded, single-target TCP connect scans using Nmap.
package nmapscan

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"tuiapp/internal/rdap"
)

const DefaultPorts = "22,80,443,445,3389,8080"
const outputLimit = 16 << 20

type Request struct {
	Target string `json:"target"`
	Ports  string `json:"ports"`
}

func Validate(request Request) (Request, error) {
	target := strings.TrimSpace(request.Target)
	if a, err := netip.ParseAddr(target); err == nil {
		a = a.Unmap()
		if a.Zone() != "" || a.IsUnspecified() || a.IsMulticast() {
			return Request{}, errors.New("Use a single unicast IPv4 or IPv6 address without a zone ID")
		}
		target = a.String()
	} else if strings.EqualFold(target, "localhost") {
		target = "localhost"
	} else {
		var err error
		target, err = rdap.Normalize(target)
		if err != nil {
			return Request{}, errors.New("Enter one hostname or IP address, without a URL, CIDR, target list or command options")
		}
	}
	ports, err := NormalizePorts(request.Ports)
	if err != nil {
		return Request{}, err
	}
	return Request{target, ports}, nil
}
func NormalizePorts(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		input = DefaultPorts
	}
	if len(input) > 254 {
		return "", errors.New("Port specification is too long")
	}
	var selected [65536]bool
	for _, part := range strings.Split(input, ",") {
		bounds := strings.Split(strings.TrimSpace(part), "-")
		if len(bounds) > 2 {
			return "", errors.New("Use ports such as 22,80,443 or a range such as 8000-8100")
		}
		values := make([]int, len(bounds))
		for i, bound := range bounds {
			bound = strings.TrimSpace(bound)
			for _, r := range bound {
				if r < '0' || r > '9' {
					return "", errors.New("Ports must be numbers from 1 to 65535")
				}
			}
			n, err := strconv.Atoi(bound)
			if err != nil || n < 1 || n > 65535 {
				return "", errors.New("Ports must be numbers from 1 to 65535")
			}
			values[i] = n
		}
		end := values[0]
		if len(values) == 2 {
			end = values[1]
		}
		if end < values[0] {
			return "", errors.New("A port range must run from the lower number to the higher number")
		}
		for n := values[0]; n <= end; n++ {
			selected[n] = true
		}
	}
	var ranges []string
	for i := 1; i <= 65535; i++ {
		if !selected[i] {
			continue
		}
		start := i
		for i < 65535 && selected[i+1] {
			i++
		}
		if start == i {
			ranges = append(ranges, strconv.Itoa(i))
		} else {
			ranges = append(ranges, fmt.Sprintf("%d-%d", start, i))
		}
	}
	return strings.Join(ranges, ","), nil
}
func Arguments(r Request) []string {
	args := []string{"-sT", "-Pn", "-n", "-T3", "--max-retries", "2", "--host-timeout", "120s", "-p", r.Ports, "-oX", "-"}
	if a, err := netip.ParseAddr(r.Target); err == nil && a.Is6() {
		args = append(args, "-6")
	}
	return append(args, r.Target)
}

func FindExecutable() (string, error) {
	if override := os.Getenv("NEXUS_NMAP_PATH"); override != "" {
		path, err := filepath.Abs(override)
		if err == nil {
			if stat, e := os.Stat(path); e == nil && !stat.IsDir() {
				return path, nil
			}
		}
		return "", errors.New("NEXUS_NMAP_PATH does not point to an Nmap executable")
	}
	if path, err := exec.LookPath("nmap"); err == nil {
		return path, nil
	}
	for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
		if root == "" {
			continue
		}
		path := filepath.Join(root, "Nmap", "nmap.exe")
		if stat, err := os.Stat(path); err == nil && !stat.IsDir() {
			return path, nil
		}
	}
	return "", errors.New("Nmap was not found. Install Nmap from nmap.org or set NEXUS_NMAP_PATH to its executable, then retry")
}

type Runner struct {
	find    func() (string, error)
	execute func(context.Context, string, []string) ([]byte, []byte, error)
	mu      sync.Mutex
	active  map[uint64]context.CancelFunc
	next    uint64
	closed  bool
	wg      sync.WaitGroup
}

// Close cancels every child and waits for it to be reaped before app exit.
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	for _, cancel := range r.active {
		cancel()
	}
	r.mu.Unlock()
	r.wg.Wait()
}

func New() *Runner                           { return &Runner{find: FindExecutable, execute: runProcess} }
func (r *Runner) Available() (string, error) { return r.find() }

type cappedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("Nmap output exceeded its size limit")
	}
	return b.Buffer.Write(p)
}
func runProcess(ctx context.Context, path string, args []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	hideWindow(cmd)
	cmd.WaitDelay = 2 * time.Second
	out := &cappedBuffer{limit: outputLimit}
	stderr := &cappedBuffer{limit: 64 << 10}
	cmd.Stdout = out
	cmd.Stderr = stderr
	err := cmd.Run()
	return out.Bytes(), stderr.Bytes(), err
}

type Port struct {
	Number   int    `json:"port"`
	Protocol string `json:"protocol"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Service  string `json:"service"`
	Method   string `json:"service_method"`
}
type PortGroup struct {
	State string `json:"state"`
	Count int    `json:"count"`
}
type Host struct {
	Addresses  []string    `json:"addresses"`
	State      string      `json:"state"`
	TimedOut   bool        `json:"timed_out"`
	Ports      []Port      `json:"ports"`
	OtherPorts []PortGroup `json:"other_ports"`
}
type Report struct {
	Request Request       `json:"request"`
	Version string        `json:"nmap_version"`
	Hosts   []Host        `json:"hosts"`
	Summary string        `json:"summary"`
	Notes   []string      `json:"notes"`
	Started time.Time     `json:"started_at"`
	Elapsed time.Duration `json:"elapsed_nanoseconds"`
}

func (r *Runner) Scan(parent context.Context, request Request) (Report, error) {
	request, err := Validate(request)
	if err != nil {
		return Report{}, err
	}
	path, err := r.find()
	if err != nil {
		return Report{}, err
	}
	ctx, cancel := context.WithTimeout(parent, 150*time.Second)
	defer cancel()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return Report{}, errors.New("Nmap runner is closed")
	}
	if r.active == nil {
		r.active = make(map[uint64]context.CancelFunc)
	}
	r.next++
	id := r.next
	r.active[id] = cancel
	r.wg.Add(1)
	r.mu.Unlock()
	defer func() { r.mu.Lock(); delete(r.active, id); r.mu.Unlock(); r.wg.Done() }()
	start := time.Now().UTC()
	output, stderr, runErr := r.execute(ctx, path, Arguments(request))
	if parent.Err() != nil {
		return Report{}, parent.Err()
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return Report{}, context.Canceled
	}
	if ctx.Err() != nil {
		return Report{}, errors.New("Scan exceeded the 150-second time limit. Try fewer ports")
	}
	report, parseErr := ParseXML(output)
	report.Request, report.Started, report.Elapsed = request, start, time.Since(start)
	if len(stderr) > 0 {
		report.Notes = append(report.Notes, rdap.SafeText(string(stderr)))
	}
	if runErr != nil {
		detail := rdap.SafeText(string(stderr))
		if detail == "" {
			detail = rdap.SafeText(runErr.Error())
		}
		return report, fmt.Errorf("Nmap could not complete the scan: %s", detail)
	}
	if parseErr != nil {
		return report, parseErr
	}
	return report, nil
}

func ParseXML(data []byte) (Report, error) {
	var raw struct {
		XMLName xml.Name `xml:"nmaprun"`
		Scanner string   `xml:"scanner,attr"`
		Version string   `xml:"version,attr"`
		Hosts   []struct {
			TimedOut string `xml:"timedout,attr"`
			Status   struct {
				State string `xml:"state,attr"`
			} `xml:"status"`
			Addresses []struct {
				Address string `xml:"addr,attr"`
				Type    string `xml:"addrtype,attr"`
			} `xml:"address"`
			Ports []struct {
				Number   int    `xml:"portid,attr"`
				Protocol string `xml:"protocol,attr"`
				State    struct {
					State  string `xml:"state,attr"`
					Reason string `xml:"reason,attr"`
				} `xml:"state"`
				Service struct {
					Name   string `xml:"name,attr"`
					Method string `xml:"method,attr"`
				} `xml:"service"`
			} `xml:"ports>port"`
			Extra []struct {
				State string `xml:"state,attr"`
				Count int    `xml:"count,attr"`
			} `xml:"ports>extraports"`
		} `xml:"host"`
		Finished struct {
			Exit    string `xml:"exit,attr"`
			Summary string `xml:"summary,attr"`
			Error   string `xml:"errormsg,attr"`
		} `xml:"runstats>finished"`
	}
	if len(data) > outputLimit {
		return Report{}, errors.New("Nmap XML exceeds the size limit")
	}
	if err := xml.Unmarshal(data, &raw); err != nil || raw.Scanner != "nmap" {
		return Report{}, errors.New("Nmap returned invalid or incomplete XML output")
	}
	r := Report{Version: rdap.SafeText(raw.Version), Summary: rdap.SafeText(raw.Finished.Summary)}
	for _, host := range raw.Hosts {
		h := Host{State: rdap.SafeText(host.Status.State), TimedOut: host.TimedOut == "true"}
		for _, address := range host.Addresses {
			if address.Type == "ipv4" || address.Type == "ipv6" {
				a, err := netip.ParseAddr(address.Address)
				if err != nil {
					return Report{}, errors.New("Invalid host address in Nmap XML")
				}
				h.Addresses = append(h.Addresses, a.String())
			}
		}
		for _, p := range host.Ports {
			if p.Number < 1 || p.Number > 65535 || p.Protocol != "tcp" {
				return Report{}, errors.New("Unexpected port in TCP scan output")
			}
			h.Ports = append(h.Ports, Port{p.Number, p.Protocol, rdap.SafeText(p.State.State), rdap.SafeText(p.State.Reason), rdap.SafeText(p.Service.Name), rdap.SafeText(p.Service.Method)})
		}
		for _, p := range host.Extra {
			if p.Count < 0 {
				return Report{}, errors.New("Invalid port count in Nmap XML")
			}
			h.OtherPorts = append(h.OtherPorts, PortGroup{rdap.SafeText(p.State), p.Count})
		}
		if h.TimedOut {
			r.Notes = append(r.Notes, "A host timed out; its port results are incomplete")
		}
		r.Hosts = append(r.Hosts, h)
	}
	if len(r.Hosts) == 0 {
		r.Notes = append(r.Notes, "No host results returned. This is not evidence that all ports are closed")
	}
	if raw.Finished.Exit != "success" {
		return r, fmt.Errorf("Nmap did not report successful completion: %s", rdap.SafeText(raw.Finished.Error))
	}
	return r, nil
}
