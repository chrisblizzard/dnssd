package dnssd

import (
	"context"
	"sync"
	"testing"
	"time"
)

// recordingConn records the interface of each query sent on it, and never
// receives a message.
type recordingConn struct {
	mu     sync.Mutex
	ifaces []string
}

func (c *recordingConn) SendQuery(q *Query) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ifaces = append(c.ifaces, q.iface.Name)
	return nil
}

func (c *recordingConn) SendResponse(resp *Response) error { return nil }

func (c *recordingConn) Read(ctx context.Context) <-chan *Request {
	return make(chan *Request)
}

func (c *recordingConn) Drain(ctx context.Context) {}

func (c *recordingConn) Close() {}

func (c *recordingConn) sent() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.ifaces...)
}

// TestLookupTypeSendsOnlyOnItsInterfaces browses on the interfaces given,
// and checks that the browse's queries go out on those alone.
func TestLookupTypeSendsOnlyOnItsInterfaces(t *testing.T) {
	browse := func(ifaces ...string) []string {
		conn := &recordingConn{}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		lookupType(ctx, "_asdf._tcp.local.", conn, func(BrowseEntry) {}, func(BrowseEntry) {}, ifaces...)
		return conn.sent()
	}

	if sent := browse("ll-none0"); len(sent) > 0 {
		t.Errorf("browsing on ll-none0, which doesn't exist, sent queries on %v, want none", sent)
	}

	ifaces := MulticastInterfaces()
	if len(ifaces) == 0 {
		t.Skip("no multicast interface to browse on")
	}
	name := ifaces[0].Name
	sent := browse(name)
	if len(sent) == 0 {
		t.Errorf("browsing on %s sent no query on it", name)
	}
	for _, iface := range sent {
		if iface != name {
			t.Errorf("browsing on %s sent a query on %s, want queries on %s alone", name, iface, name)
		}
	}
}
