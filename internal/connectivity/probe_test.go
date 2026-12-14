package connectivity

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"testing"
	"time"
)

func TestValidation(t *testing.T) {
	for _, target := range []string{"127.0.0.1", "192.168.1.10", "8.8.8.8", "::1", "2606:4700:4700::1111"} {
		if _, err := Validate(target, time.Second, 20); err != nil {
			t.Fatal(target, err)
		}
	}
	for _, target := range []string{"example.com", "1.2.3.4:80", "0.0.0.0", "::", "224.0.0.1", "ff02::1", "255.255.255.255", "fe80::1"} {
		if _, err := Validate(target, time.Second, 20); err == nil {
			t.Fatal("accepted", target)
		}
	}
	for _, r := range []Request{{Interval: time.Millisecond, Count: 20}, {Interval: time.Hour, Count: 20}, {Interval: time.Second, Count: 0}, {Interval: time.Second, Count: 301}} {
		if _, err := Validate("127.0.0.1", r.Interval, r.Count); err == nil {
			t.Fatal("accepted limits")
		}
	}
}
func TestStats(t *testing.T) {
	s := Stats{Sent: 3}
	s.Add(Reply{RTT: 10 * time.Millisecond})
	s.Add(Reply{RTT: 30 * time.Millisecond})
	s.Add(Reply{Err: errors.New("timeout")})
	if s.Min != 10 || s.Max != 30 || s.Mean != 20 || s.Deviation() != 10 || math.Abs(s.Loss()-100.0/3) > 0.001 {
		t.Fatalf("%+v", s)
	}
}
func TestRunPacingAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls []time.Time
	var events []Event
	Run(ctx, Request{netip.MustParseAddr("127.0.0.1"), 250 * time.Millisecond, 3}, func(context.Context, netip.Addr) Reply { calls = append(calls, time.Now()); return Reply{} }, func(e Event) {
		events = append(events, e)
		if e.Sequence == 2 && !e.Sending {
			cancel()
		}
	})
	if len(calls) != 2 || calls[1].Sub(calls[0]) < 240*time.Millisecond || len(events) != 4 {
		t.Fatalf("calls %v events %v", calls, events)
	}
}
func TestRunCompletes(t *testing.T) {
	var events []Event
	Run(context.Background(), Request{netip.MustParseAddr("::1"), time.Second, 1}, func(context.Context, netip.Addr) Reply { return Reply{} }, func(e Event) { events = append(events, e) })
	if len(events) != 3 || !events[0].Sending || !events[2].Done {
		t.Fatal(events)
	}
}
