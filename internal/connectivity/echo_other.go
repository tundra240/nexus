//go:build !windows

package connectivity

import (
	"context"
	"fmt"
	"net/netip"
)

func Echo(context.Context, netip.Addr) Reply {
	return Reply{Err: fmt.Errorf("native ICMP connectivity currently requires Windows")}
}
