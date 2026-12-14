package rdap

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"testing"
	"time"
)

func TestIPLongestPrefixAndRegistryNames(t *testing.T) {
	reg := bootstrap{Services: [][][]string{{{"1.0.0.0/8"}, {"https://general.example/"}}, {{"1.1.1.0/24"}, {"http://insecure.example/", "https://specific.example/rdap/"}}}}
	urls, err := ipEndpoints(reg, netip.MustParseAddr("1.1.1.1"))
	if err != nil || len(urls) != 1 || urls[0] != "https://specific.example/rdap/ip/1.1.1.1" {
		t.Fatalf("%v %v", urls, err)
	}
	if _, err = ipEndpoints(reg, netip.MustParseAddr("8.8.8.8")); err == nil {
		t.Fatal("unmatched IP accepted")
	}
	if rirName("https://rdap.arin.net/registry/ip/1.1.1.1") != "ARIN" || rirName("https://rdap.db.ripe.net/ip/1.1.1.1") != "RIPE NCC" {
		t.Fatal("RIR identification")
	}
}
func TestIPRegistrationValidation(t *testing.T) {
	for _, tc := range []struct {
		ip, start, end, version string
		valid                   bool
	}{
		{"1.1.1.1", "1.1.1.0", "1.1.1.255", "ipv4", true}, {"2606:4700::1111", "2606:4700::", "2606:4700:ffff:ffff:ffff:ffff:ffff:ffff", "ipv6", true}, {"1.1.1.1", "8.8.8.0", "8.8.8.255", "ipv4", false}, {"1.1.1.1", "::", "ffff::", "ipv4", false},
	} {
		t.Run(tc.ip+tc.start, func(t *testing.T) {
			c, s := serverClient(t, func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprintf(w, `{"objectClassName":"ip network","name":"TEST-NETWORK","startAddress":%q,"endAddress":%q,"country":"AU","entities":[{"roles":["registrant"],"vcardArray":["vcard",[["org",{},"text","Example Operator"]]]}]}`, tc.start, tc.end)
			})
			prefix := "0.0.0.0/0"
			if tc.version == "ipv6" {
				prefix = "::/0"
			}
			c.ipRegistries = map[string]ipCache{tc.version: {bootstrap{Services: [][][]string{{{prefix}, {s.URL + "/"}}}}, time.Now().Add(time.Hour)}}
			r, err := c.LookupIP(context.Background(), netip.MustParseAddr(tc.ip))
			if tc.valid {
				if err != nil || r.Operator != "Example Operator" || r.Country != "AU" || r.Start != tc.start {
					t.Fatalf("%+v %v", r, err)
				}
			} else if err == nil {
				t.Fatal("unrelated network accepted")
			}
		})
	}
}
