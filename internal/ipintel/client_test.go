package ipintel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tuiapp/internal/rdap"
)

type registryStub struct {
	calls atomic.Int32
	err   error
}

func (r *registryStub) LookupIP(ctx context.Context, a netip.Addr) (rdap.IPNetwork, error) {
	r.calls.Add(1)
	return rdap.IPNetwork{Name: "EXAMPLE", Operator: "Example Operator", Start: "1.1.1.0", End: "1.1.1.255", Country: "AU", RIR: "APNIC", Source: "https://rdap.apnic.net/ip/1.1.1.1"}, r.err
}
func testClient(t *testing.T, key string, handler http.HandlerFunc) (*Client, *registryStub) {
	t.Helper()
	s := httptest.NewTLSServer(handler)
	t.Cleanup(s.Close)
	reg := &registryStub{}
	c := NewClient(reg, key)
	c.http.Transport = s.Client().Transport
	c.ripeBase = s.URL
	c.abuseURL = s.URL + "/check"
	return c, reg
}
func fixture(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/network-info/data.json":
		fmt.Fprint(w, `{"status":"ok","data":{"prefix":"1.1.1.0/24","asns":["13335","64500"]}}`)
	case "/as-overview/data.json":
		fmt.Fprintf(w, `{"status":"ok","data":{"resource":%q,"holder":"Example Network"}}`, r.URL.Query().Get("resource"))
	case "/check":
		fmt.Fprint(w, `{"data":{"ipAddress":"1.1.1.1","abuseConfidenceScore":17,"totalReports":4,"lastReportedAt":"2026-12-01T12:00:00Z"}}`)
	default:
		http.NotFound(w, r)
	}
}
func TestAddressValidationAndClassification(t *testing.T) {
	for _, bad := range []string{"", "example.com", "1.2.3.999", "01.2.3.4", "1.1.1.1:443", "https://1.1.1.1", "1.1.1.1/24", "[2001:db8::1]", "fe80::1%eth0", "1.1.1.1 2.2.2.2"} {
		if _, err := Parse(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, tc := range []struct {
		ip, label string
		public    bool
	}{
		{"1.1.1.1", "Public unicast", true}, {"2606:4700:4700::1111", "Public unicast", true}, {"::ffff:192.168.1.1", "Private", false}, {"10.0.0.1", "Private", false}, {"172.16.0.1", "Private", false}, {"172.15.0.1", "Public", true}, {"100.64.0.1", "CGNAT", false}, {"127.0.0.1", "Loopback", false}, {"169.254.1.1", "Link-local", false}, {"192.0.2.1", "Documentation", false}, {"198.18.0.1", "Benchmarking", false}, {"224.0.0.1", "Multicast", false}, {"255.255.255.255", "broadcast", false}, {"192.0.0.9", "anycast", true}, {"192.0.0.8", "protocol", false}, {"::", "Unspecified", false}, {"::1", "Loopback", false}, {"fd00::1", "Private", false}, {"fe80::1", "Link-local", false}, {"ff02::1", "Multicast", false}, {"2001:db8::1", "Documentation", false}, {"3fff::1", "Documentation", false}, {"2001:1::3", "anycast", true}, {"100:0:0:1::1", "Dummy", false}, {"4000::1", "Reserved", false},
	} {
		a, err := Parse(tc.ip)
		if err != nil {
			t.Fatal(err)
		}
		c := Classify(a)
		if c.Public != tc.public || !strings.Contains(c.Label, tc.label) {
			t.Fatalf("%s: %+v", tc.ip, c)
		}
	}
}
func TestPrivateAddressesNeverLeaveMachine(t *testing.T) {
	c, reg := testClient(t, "test-key", func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected external request") })
	r, err := c.Lookup(context.Background(), "::ffff:10.0.0.1")
	if err != nil || r.IP != "10.0.0.1" || r.Classification.Public || reg.calls.Load() != 0 || r.Reputation.Score != nil {
		t.Fatalf("bad local result %+v %v", r, err)
	}
}
func TestCompleteReport(t *testing.T) {
	var checks atomic.Int32
	c, _ := testClient(t, "test-key", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/check" {
			checks.Add(1)
			if r.Header.Get("Key") != "test-key" || r.URL.Query().Get("ipAddress") != "1.1.1.1" || r.URL.Query().Get("maxAgeInDays") != "90" {
				t.Error("wrong reputation request")
			}
		} else if r.Header.Get("Key") != "" {
			t.Error("key sent to unrelated provider")
		}
		fixture(w, r)
	})
	r, err := c.Lookup(context.Background(), "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if r.Network == nil || r.Network.RIR != "APNIC" || len(r.Routing.ASNs) != 2 || r.Routing.ASNs[0].Number != 13335 || r.Routing.ASNs[0].Holder != "Example Network" || r.Routing.Prefix != "1.1.1.0/24" {
		t.Fatalf("incomplete %+v", r)
	}
	if r.Reputation.Score == nil || *r.Reputation.Score != 17 || *r.Reputation.Reports != 4 || len(r.Warnings) != 0 || checks.Load() != 1 {
		t.Fatalf("bad indicators %+v", r)
	}
}
func TestPartialAndUnconfigured(t *testing.T) {
	c, reg := testClient(t, "", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/check" {
			t.Error("called unconfigured provider")
		}
		http.Error(w, "failure", 503)
	})
	reg.err = errors.New("registration unavailable")
	r, err := c.Lookup(context.Background(), "1.1.1.1")
	if err != nil || r.Network != nil || len(r.Warnings) != 2 || r.Reputation.Score != nil || !strings.Contains(r.Reputation.Status, "Not configured") {
		t.Fatalf("partial %+v %v", r, err)
	}
}
func TestProviderFailuresNeverLookClean(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"rate limit", "{}", 429}, {"bad key", "{}", 401}, {"invalid", "oops", 200}, {"missing", "{}", 200}, {"wrong IP", `{"data":{"ipAddress":"8.8.8.8","abuseConfidenceScore":0,"totalReports":0}}`, 200}, {"bad score", `{"data":{"ipAddress":"1.1.1.1","abuseConfidenceScore":101,"totalReports":0}}`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := testClient(t, "test-key", func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/check" {
					w.WriteHeader(tc.status)
					fmt.Fprint(w, tc.body)
				} else {
					fixture(w, r)
				}
			})
			r, err := c.Lookup(context.Background(), "1.1.1.1")
			if err != nil || r.Reputation.Score != nil || r.Reputation.Status != "Unavailable" || len(r.Warnings) == 0 {
				t.Fatalf("failure shown as clean: %+v %v", r, err)
			}
		})
	}
}
func TestPrefixMismatchAndCancellation(t *testing.T) {
	c, _ := testClient(t, "", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":"ok","data":{"prefix":"8.8.8.0/24","asns":["15169"]}}`)
	})
	r, err := c.Lookup(context.Background(), "1.1.1.1")
	if err != nil || len(r.Routing.ASNs) != 0 || len(r.Warnings) != 1 {
		t.Fatalf("mismatch %+v %v", r, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = c.Lookup(ctx, "1.1.1.1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel %v", err)
	}
}
func TestReputationRedirectDoesNotLeakKey(t *testing.T) {
	var leaked atomic.Bool
	destination := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
	defer destination.Close()
	c, _ := testClient(t, "test-key", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/check" {
			http.Redirect(w, r, destination.URL, http.StatusFound)
		} else {
			fixture(w, r)
		}
	})
	r, err := c.Lookup(context.Background(), "1.1.1.1")
	if err != nil || leaked.Load() || r.Reputation.Score != nil {
		t.Fatal("redirect handling failed")
	}
}
func TestExports(t *testing.T) {
	a, _ := Parse("2001:db8::1")
	r := Report{SchemaVersion: 1, IP: a.String(), Classification: Classify(a), Retrieved: time.Now().UTC(), Warnings: []string{"Local report"}}
	dir := t.TempDir()
	p1, err := Export(r, dir, "json")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Export(r, dir, "json")
	if err != nil || p1 == p2 {
		t.Fatal("export overwrote a file")
	}
	data, err := os.ReadFile(p1)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Report
	if json.Unmarshal(data, &decoded) != nil || decoded.IP != r.IP || decoded.Reputation.Score != nil {
		t.Fatal("JSON report changed meaning")
	}
	p3, err := Export(r, dir, "txt")
	if err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(p3)
	if !strings.Contains(string(data), "OSINT-02") || !strings.Contains(string(data), "Documentation") {
		t.Fatal("text report incomplete")
	}
	if _, err = Export(r, p1, "txt"); err == nil {
		t.Fatal("unwritable export accepted")
	}
	if _, err = Export(r, dir, "exe"); err == nil {
		t.Fatal("invalid format accepted")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) != 3 {
		t.Fatal("unexpected files")
	}
}
