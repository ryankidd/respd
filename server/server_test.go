package server

import (
	"io"
	"log"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/ryankidd/respd/resp"
)

// newTestServer starts a server on a loopback port and returns it along with a
// connected client Reader/Writer pair. It registers cleanup on the test.
func newTestServer(t *testing.T) (*resp.Reader, *resp.Writer) {
	t.Helper()

	srv, err := New("127.0.0.1:0", log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	go srv.Serve()

	conn, err := net.DialTimeout("tcp", srv.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}

	t.Cleanup(func() {
		conn.Close()
		srv.Close()
	})

	return resp.NewReader(conn), resp.NewWriter(conn)
}

// request encodes a command as an array of bulk strings, the form real clients
// use, and reads back the single reply.
func request(t *testing.T, r *resp.Reader, w *resp.Writer, parts ...string) resp.Value {
	t.Helper()

	items := make([]resp.Value, len(parts))
	for i, p := range parts {
		items[i] = resp.BulkStringValue(p)
	}
	if err := w.WriteValue(resp.ArrayValue(items...)); err != nil {
		t.Fatalf("write request %v: %v", parts, err)
	}
	reply, err := r.ReadValue()
	if err != nil {
		t.Fatalf("read reply for %v: %v", parts, err)
	}
	return reply
}

func TestPing(t *testing.T) {
	r, w := newTestServer(t)

	if got := request(t, r, w, "PING"); !reflect.DeepEqual(got, resp.SimpleStringValue("PONG")) {
		t.Errorf("PING: got %+v, want +PONG", got)
	}
	// Command names are matched case-insensitively.
	if got := request(t, r, w, "ping", "hello"); !reflect.DeepEqual(got, resp.BulkStringValue("hello")) {
		t.Errorf("PING hello: got %+v, want bulk \"hello\"", got)
	}
}

func TestEcho(t *testing.T) {
	r, w := newTestServer(t)

	if got := request(t, r, w, "ECHO", "world"); !reflect.DeepEqual(got, resp.BulkStringValue("world")) {
		t.Errorf("ECHO world: got %+v, want bulk \"world\"", got)
	}
}

func TestErrors(t *testing.T) {
	r, w := newTestServer(t)

	if got := request(t, r, w, "NOPE"); got.Type != resp.Error {
		t.Errorf("unknown command: got %+v, want an error", got)
	}
	if got := request(t, r, w, "ECHO", "a", "b"); got.Type != resp.Error {
		t.Errorf("ECHO with two args: got %+v, want an error", got)
	}
}
