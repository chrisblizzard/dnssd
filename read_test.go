package dnssd

import (
	"context"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// TestReadersStopAtADeadline reads from a connection with a context that
// ends by its deadline, then closes the connection, as LookupType does when
// its context ends. The connection's readers must return, rather than read
// from the closed sockets in a loop.
func TestReadersStopAtADeadline(t *testing.T) {
	before := readers()

	conn, err := newMDNSConn(loopbackInterface(t).Name)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	conn.Read(ctx)
	if is, want := readers(), before; is <= want {
		t.Fatalf("%v readers after Read, want more than %v", is, want)
	}

	time.Sleep(100 * time.Millisecond)
	conn.close()

	deadline := time.Now().Add(2 * time.Second)
	for readers() > before {
		if time.Now().After(deadline) {
			t.Fatalf("%v readers still running 2s after the connection closed, want %v", readers(), before)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestReaderReturnsWhenNobodyReads reads from a connection without taking
// from its channel, and sends the connection a response, so a reader holds
// a packet nobody takes, as when a browse ends while a packet arrives. Once
// the context is canceled and the connection closed, the reader must
// return, rather than wait to send the packet.
func TestReaderReturnsWhenNobodyReads(t *testing.T) {
	before := readers()

	conn, err := newMDNSConn(loopbackInterface(t).Name)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conn.Read(ctx)

	sender, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 5353})
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()

	m := new(dns.Msg)
	m.Response = true
	m.Answer = []dns.RR{&dns.A{
		Hdr: dns.RR_Header{Name: "Computer.local.", Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 120},
		A:   net.IPv4(192, 0, 2, 1),
	}}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.Write(b); err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)
	cancel()
	conn.close()

	deadline := time.Now().Add(2 * time.Second)
	for readers() > before {
		if time.Now().After(deadline) {
			stacks := readerStacks()
			t.Fatalf("%v readers still running 2s after the connection closed, want %v:\n\n%s", len(stacks), before, strings.Join(stacks, "\n\n"))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// readers returns how many goroutines are running a connection's reader.
func readers() int {
	return len(readerStacks())
}

// readerStacks returns the stack of each goroutine running a connection's
// reader.
func readerStacks() []string {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}

	var stacks []string
	for _, g := range strings.Split(string(buf), "\n\n") {
		if strings.Contains(g, "(*mdnsConn).readInto") {
			stacks = append(stacks, g)
		}
	}
	return stacks
}
