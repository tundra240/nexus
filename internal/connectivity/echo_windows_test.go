package connectivity

import (
	"context"
	"net/netip"
	"os"
	"testing"
)

func TestNativeLoopback(t *testing.T) {
	if os.Getenv("NEXUS_TEST_ICMP") != "1" {
		t.Skip("set NEXUS_TEST_ICMP=1 for local ICMP smoke test")
	}
	for _, target := range []string{"127.0.0.1", "::1"} {
		t.Run(target, func(t *testing.T) {
			r := Echo(context.Background(), netip.MustParseAddr(target))
			if r.Err != nil {
				t.Fatal(r.Err)
			}
			if r.RTT < 0 {
				t.Fatal(r)
			}
		})
	}
}
