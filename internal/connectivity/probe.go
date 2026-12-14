// Package connectivity provides bounded, single-target ICMP connectivity tests.
package connectivity

import (
	"context"
	"fmt"
	"math"
	"net/netip"
	"time"

	"tuiapp/internal/ipintel"
)

type Request struct {
	Address  netip.Addr
	Interval time.Duration
	Count    int
}

func Validate(target string, interval time.Duration, count int) (Request, error) {
	a, err := ipintel.Parse(target)
	if err != nil {
		return Request{}, err
	}
	if a.IsMulticast() || a.IsUnspecified() || a == netip.MustParseAddr("255.255.255.255") {
		return Request{}, fmt.Errorf("Enter a single unicast device address")
	}
	if a.Is6() && a.IsLinkLocalUnicast() {
		return Request{}, fmt.Errorf("Use a routable IPv6 address; scoped link-local addresses are not supported")
	}
	if interval < 1*time.Millisecond || interval > 10*time.Second {
		return Request{}, fmt.Errorf("Interval must be 1–10000 ms")
	}
	if count < 1 || count > 300 {
		return Request{}, fmt.Errorf("Packet count must be 1–10000")
	}
	return Request{a, interval, count}, nil
}

type Reply struct {
	RTT time.Duration
	Err error
}
type Probe func(context.Context, netip.Addr) Reply
type Event struct {
	Sequence      int
	At            time.Time
	Sending, Done bool
	Reply         Reply
}

// Run emits requests and results in order, never overlapping probes or catching
// up missed ticks. Cancellation interrupts pacing; an OS probe takes <= 1s.
func Run(ctx context.Context, r Request, probe Probe, emit func(Event)) {
	for n := 1; n <= r.Count; n++ {
		if ctx.Err() != nil {
			return
		}
		started := time.Now()
		emit(Event{Sequence: n, At: started, Sending: true})
		reply := probe(ctx, r.Address)
		if ctx.Err() != nil {
			return
		}
		emit(Event{Sequence: n, At: time.Now(), Reply: reply})
		if n < r.Count {
			timer := time.NewTimer(max(0, r.Interval-time.Since(started)))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}
	emit(Event{At: time.Now(), Done: true})
}

type Stats struct {
	Sent, Received, Failed int
	Min, Max, Mean, m2     float64
}

func (s *Stats) Add(r Reply) {
	if r.Err != nil {
		s.Failed++
		return
	}
	ms := float64(r.RTT) / float64(time.Millisecond)
	s.Received++
	if s.Received == 1 {
		s.Min = ms
	}
	s.Min = math.Min(s.Min, ms)
	s.Max = math.Max(s.Max, ms)
	delta := ms - s.Mean
	s.Mean += delta / float64(s.Received)
	s.m2 += delta * (ms - s.Mean)
}
func (s Stats) Loss() float64 {
	if s.Received+s.Failed == 0 {
		return 0
	}
	return 100 * float64(s.Failed) / float64(s.Received+s.Failed)
}
func (s Stats) Deviation() float64 {
	if s.Received == 0 {
		return 0
	}
	return math.Sqrt(s.m2 / float64(s.Received))
}
func Filter(a netip.Addr) string {
	if a.Is4() {
		return "icmp && ip.addr == " + a.String()
	}
	return "icmpv6 && ipv6.addr == " + a.String()
}
