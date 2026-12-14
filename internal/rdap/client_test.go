package rdap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const record = `{"objectClassName":"domain","ldhName":"EXAMPLE.COM","handle":"D123","status":["active","client transfer prohibited"],"events":[{"eventAction":"registration","eventDate":"1995-08-14T04:00:00Z"},{"eventAction":"expiration","eventDate":"2030-08-13T04:00:00Z"}],"nameservers":[{"ldhName":"NS1.EXAMPLE.NET"}],"secureDNS":{"delegationSigned":true},"entities":[{"roles":["registrar"],"vcardArray":["vcard",[["fn",{},"text","Example Registrar"],["org",{},"text",["Example","Registry"]]]],"publicIds":[{"type":"IANA Registrar ID","identifier":"123"}],"entities":[{"roles":["abuse"],"vcardArray":["vcard",[["email",{},"text","abuse@example.net"]]]}]}],"notices":[{"title":"Privacy","description":["Some information is redacted."]}]}`

func serverClient(t *testing.T, handler http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	c := NewClient()
	c.http.Transport = server.Client().Transport
	c.bootstrapURL = server.URL + "/bootstrap"
	return c, server
}

func TestNormalize(t *testing.T) {
	for _, input := range []string{" Example.COM. ", "example.com"} {
		if got, err := Normalize(input); err != nil || got != "example.com" {
			t.Fatalf("%q %v", got, err)
		}
	}
	for _, input := range []string{"", "com", "127.0.0.1", "https://example.com", "a@example.com", "example.com/path", "example.com:443", "a..com", "-a.com", "a-.com", "a_b.com", "éxample.com", strings.Repeat("a", 64) + ".com"} {
		if _, err := Normalize(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	if _, err := Normalize("xn--bcher-kva.de"); err != nil {
		t.Fatal(err)
	}
}

func TestLookupUsesBootstrapAndCachesDirectory(t *testing.T) {
	bootstrapRequests := 0
	c, server := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") == "" || r.Header.Get("User-Agent") == "" {
			t.Error("missing headers")
		}
		switch r.URL.Path {
		case "/bootstrap":
			bootstrapRequests++
			fmt.Fprintf(w, `{"services":[[["com"],["https://%s/rdap/"]]]}`, r.Host)
		case "/rdap/domain/example.com":
			fmt.Fprint(w, record)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	for i := 0; i < 2; i++ {
		result, err := c.Lookup(context.Background(), "Example.COM.")
		if err != nil {
			t.Fatal(err)
		}
		if result.Registrar != "Example Registrar" || result.RegistrarID != "123" || result.DNSSEC != "Signed delegation" {
			t.Fatalf("bad result %+v", result)
		}
		if len(result.Events) != 2 || len(result.Nameservers) != 1 || len(result.Contacts) != 2 || result.Contacts[1].Email != "abuse@example.net" {
			t.Fatalf("missing fields %+v", result)
		}
		if result.Source != server.URL+"/rdap/domain/example.com" || result.Retrieved.IsZero() {
			t.Fatal("missing provenance")
		}
	}
	if bootstrapRequests != 1 {
		t.Fatalf("directory requests: %d", bootstrapRequests)
	}
}

func TestDiscoveryLongestSuffixAndHTTPS(t *testing.T) {
	reg := bootstrap{Services: [][][]string{{{"uk"}, {"https://general.example/"}}, {{"co.uk"}, {"http://insecure.example/", "https://specific.example/v1/"}}}}
	endpoints, err := discover(reg, "example.co.uk")
	if err != nil || len(endpoints) != 1 || endpoints[0] != "https://specific.example/v1/domain/example.co.uk" {
		t.Fatalf("%v %v", endpoints, err)
	}
	if _, err = discover(reg, "example.notuk"); err == nil {
		t.Fatal("suffix boundary ignored")
	}
	if _, err = discover(bootstrap{Services: [][][]string{{{"com"}, {"http://insecure.example/"}}}}, "example.com"); err == nil {
		t.Fatal("insecure URL accepted")
	}
}

func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"not-found", 404, "{}", "does not prove"},
		{"rate-limit", 429, "{}", "Retry-After: 60"},
		{"server", 503, "{}", "HTTP 503"},
		{"invalid", 200, "<html>", "invalid RDAP JSON"},
		{"wrong-class", 200, `{"objectClassName":"entity"}`, "domain record"},
		{"wrong-domain", 200, `{"objectClassName":"domain","ldhName":"other.com"}`, "does not match"},
		{"oversize", 200, strings.Repeat(" ", maxResponse+1), "4 MiB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/bootstrap" {
					fmt.Fprintf(w, `{"services":[[["com"],["https://%s/"]]]}`, r.Host)
					return
				}
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			})
			_, err := c.Lookup(context.Background(), "example.com")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestRedirectsAndCancellation(t *testing.T) {
	c, _ := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bootstrap" {
			fmt.Fprintf(w, `{"services":[[["com"],["https://%s/"]]]}`, r.Host)
			return
		}
		http.Redirect(w, r, "http://example.com/domain/example.com", http.StatusFound)
	})
	if _, err := c.Lookup(context.Background(), "example.com"); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("downgrade: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Lookup(ctx, "example.com"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestMissingFieldsAndTerminalSafety(t *testing.T) {
	var raw domainResponse
	if err := json.Unmarshal([]byte(`{"objectClassName":"domain","ldhName":"example.com","entities":[{"roles":["registrant"],"vcardArray":["vcard",[["fn",{},"text","\u001b[2Jbad\nname\u202e"]]]}]} `), &raw); err != nil {
		t.Fatal(err)
	}
	r := summarize(raw, "https://rdap.example/domain/example.com", time.Now())
	if r.DNSSEC != "Not published" || r.Registrar != "" {
		t.Fatal("missing fields invented")
	}
	if r.Contacts[0].Name != "bad name" {
		t.Fatalf("unsafe text %q", r.Contacts[0].Name)
	}
	if strings.ContainsAny(SafeText("\x1b]0;evil\ahello\tworld"), "\x1b\a\t") {
		t.Fatal("control sequence retained")
	}
}
