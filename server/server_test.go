package server

import (
	"fmt"
	"io"
	"log"
	"net"
	"reflect"
	"sort"
	"sync"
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

func TestSetGet(t *testing.T) {
	r, w := newTestServer(t)

	if got := request(t, r, w, "GET", "missing"); !got.Null {
		t.Errorf("GET missing: got %+v, want null bulk", got)
	}
	if got := request(t, r, w, "SET", "k", "v"); !reflect.DeepEqual(got, resp.SimpleStringValue("OK")) {
		t.Errorf("SET k v: got %+v, want +OK", got)
	}
	if got := request(t, r, w, "GET", "k"); !reflect.DeepEqual(got, resp.BulkStringValue("v")) {
		t.Errorf("GET k: got %+v, want bulk \"v\"", got)
	}
	// A second SET overwrites, and the keyspace is shared across requests.
	if got := request(t, r, w, "SET", "k", "v2"); got.Type != resp.SimpleString {
		t.Errorf("SET k v2: got %+v, want +OK", got)
	}
	if got := request(t, r, w, "GET", "k"); !reflect.DeepEqual(got, resp.BulkStringValue("v2")) {
		t.Errorf("GET k after overwrite: got %+v, want bulk \"v2\"", got)
	}
}

func TestDelExists(t *testing.T) {
	r, w := newTestServer(t)

	request(t, r, w, "SET", "a", "1")
	request(t, r, w, "SET", "b", "2")

	if got := request(t, r, w, "EXISTS", "a", "b", "a"); !reflect.DeepEqual(got, resp.IntegerValue(3)) {
		t.Errorf("EXISTS a b a: got %+v, want :3", got)
	}
	if got := request(t, r, w, "DEL", "a", "missing", "b"); !reflect.DeepEqual(got, resp.IntegerValue(2)) {
		t.Errorf("DEL a missing b: got %+v, want :2", got)
	}
	if got := request(t, r, w, "EXISTS", "a"); !reflect.DeepEqual(got, resp.IntegerValue(0)) {
		t.Errorf("EXISTS a after DEL: got %+v, want :0", got)
	}
}

func TestKeys(t *testing.T) {
	r, w := newTestServer(t)

	request(t, r, w, "SET", "user:1", "a")
	request(t, r, w, "SET", "user:2", "b")
	request(t, r, w, "SET", "session", "c")

	got := request(t, r, w, "KEYS", "user:*")
	if got.Type != resp.Array {
		t.Fatalf("KEYS user:*: got %+v, want an array", got)
	}
	names := make([]string, len(got.Array))
	for i, item := range got.Array {
		names[i] = item.Str
	}
	sort.Strings(names)
	if !reflect.DeepEqual(names, []string{"user:1", "user:2"}) {
		t.Errorf("KEYS user:*: got %v, want [user:1 user:2]", names)
	}
}

func TestKeyspaceArgErrors(t *testing.T) {
	r, w := newTestServer(t)

	for _, parts := range [][]string{
		{"GET"},
		{"GET", "a", "b"},
		{"SET", "a"},
		{"DEL"},
		{"EXISTS"},
		{"KEYS"},
	} {
		if got := request(t, r, w, parts...); got.Type != resp.Error {
			t.Errorf("%v: got %+v, want an error", parts, got)
		}
	}
}

// TestConcurrentConnections opens several TCP connections at once and runs a
// SET/GET cycle on each. Every goroutine writes a key only it knows about and
// reads it back, checking that replies are correct under contention on the
// shared keyspace. The test is designed to surface data races when run with
// the race detector.
func TestConcurrentConnections(t *testing.T) {
	srv, err := New("127.0.0.1:0", log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	go srv.Serve()
	t.Cleanup(func() { srv.Close() })

	const clients = 25
	const rounds = 50

	var wg sync.WaitGroup
	for c := 0; c < clients; c++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			conn, err := net.DialTimeout("tcp", srv.Addr().String(), 2*time.Second)
			if err != nil {
				t.Errorf("dial: %v", err)
				return
			}
			defer conn.Close()

			r := resp.NewReader(conn)
			w := resp.NewWriter(conn)

			for i := 0; i < rounds; i++ {
				key := fmt.Sprintf("c%d:k%d", id, i)
				val := fmt.Sprintf("v%d", i)

				if got := requestConcurrent(t, r, w, "SET", key, val); got.Type != resp.SimpleString || got.Str != "OK" {
					t.Errorf("client %d round %d SET: got %+v, want +OK", id, i, got)
					return
				}
				if got := requestConcurrent(t, r, w, "GET", key); got.Type != resp.BulkString || got.Str != val {
					t.Errorf("client %d round %d GET: got %+v, want bulk %q", id, i, got, val)
					return
				}
			}
		}(c)
	}
	wg.Wait()
}

// requestConcurrent is a minimal copy of request that does not call t.Helper,
// so failures are attributed to the goroutine rather than this function.
func requestConcurrent(t *testing.T, r *resp.Reader, w *resp.Writer, parts ...string) resp.Value {
	items := make([]resp.Value, len(parts))
	for i, p := range parts {
		items[i] = resp.BulkStringValue(p)
	}
	if err := w.WriteValue(resp.ArrayValue(items...)); err != nil {
		t.Errorf("write %v: %v", parts, err)
		return resp.Value{}
	}
	reply, err := r.ReadValue()
	if err != nil {
		t.Errorf("read reply for %v: %v", parts, err)
		return resp.Value{}
	}
	return reply
}
