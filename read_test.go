package dnssd

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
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

// readers returns how many goroutines are running a connection's reader.
func readers() int {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			buf = buf[:n]
			break
		}
		buf = make([]byte, 2*len(buf))
	}

	n := 0
	for _, g := range strings.Split(string(buf), "\n\n") {
		if strings.Contains(g, "(*mdnsConn).readInto") {
			n++
		}
	}
	return n
}
