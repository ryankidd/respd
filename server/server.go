// Package server implements a TCP server that speaks RESP and dispatches the
// commands it understands: the connection-level PING and ECHO, and the
// keyspace commands GET, SET, DEL, EXISTS and KEYS. Every connection shares a
// single in-memory keyspace; the connection handling and command framing are
// structured so further commands can be added without changing the transport
// layer.
package server

import (
	"errors"
	"io"
	"log"
	"net"
	"strings"

	"github.com/ryankidd/respd/resp"
)

// Server accepts connections on a listener and serves RESP commands.
type Server struct {
	ln    net.Listener
	log   *log.Logger
	store *store
}

// New returns a Server bound to addr (for example ":6380"). The listener is
// opened immediately so that a bind failure is reported to the caller.
func New(addr string, logger *log.Logger) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Server{ln: ln, log: logger, store: newStore()}, nil
}

// Addr returns the address the server is listening on.
func (s *Server) Addr() net.Addr {
	return s.ln.Addr()
}

// Close stops the server from accepting new connections.
func (s *Server) Close() error {
	return s.ln.Close()
}

// Serve accepts connections until the listener is closed, handling each in its
// own goroutine. It returns the error that caused the accept loop to stop.
func (s *Server) Serve() error {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return err
		}
		go s.handleConn(conn)
	}
}

// handleConn runs the read/eval/write loop for a single client connection.
func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()

	r := resp.NewReader(conn)
	w := resp.NewWriter(conn)

	for {
		v, err := r.ReadValue()
		if err != nil {
			if err != io.EOF && !errors.Is(err, net.ErrClosed) {
				s.log.Printf("read from %s: %v", conn.RemoteAddr(), err)
			}
			return
		}

		reply := s.dispatch(v)
		if err := w.WriteValue(reply); err != nil {
			s.log.Printf("write to %s: %v", conn.RemoteAddr(), err)
			return
		}
	}
}

// command extracts a command name and its arguments from a request value.
// Clients send commands as an array of bulk strings; the command name is
// matched case-insensitively.
func command(v resp.Value) (name string, args []string, ok bool) {
	if v.Type != resp.Array || v.Null || len(v.Array) == 0 {
		return "", nil, false
	}
	parts := make([]string, len(v.Array))
	for i, item := range v.Array {
		if item.Type != resp.BulkString || item.Null {
			return "", nil, false
		}
		parts[i] = item.Str
	}
	return strings.ToUpper(parts[0]), parts[1:], true
}

// dispatch evaluates a request against the server's keyspace and returns the
// reply value.
func (s *Server) dispatch(v resp.Value) resp.Value {
	name, args, ok := command(v)
	if !ok {
		return resp.ErrorValue("ERR malformed request")
	}

	switch name {
	case "PING":
		return ping(args)
	case "ECHO":
		return echo(args)
	case "GET":
		return s.get(args)
	case "SET":
		return s.set(args)
	case "DEL":
		return s.del(args)
	case "EXISTS":
		return s.exists(args)
	case "KEYS":
		return s.keys(args)
	default:
		return resp.ErrorValue("ERR unknown command '" + name + "'")
	}
}

func ping(args []string) resp.Value {
	switch len(args) {
	case 0:
		return resp.SimpleStringValue("PONG")
	case 1:
		return resp.BulkStringValue(args[0])
	default:
		return resp.ErrorValue("ERR wrong number of arguments for 'ping' command")
	}
}

func echo(args []string) resp.Value {
	if len(args) != 1 {
		return resp.ErrorValue("ERR wrong number of arguments for 'echo' command")
	}
	return resp.BulkStringValue(args[0])
}

func (s *Server) get(args []string) resp.Value {
	if len(args) != 1 {
		return resp.ErrorValue("ERR wrong number of arguments for 'get' command")
	}
	if v, ok := s.store.get(args[0]); ok {
		return resp.BulkStringValue(v)
	}
	return resp.NullBulkString()
}

func (s *Server) set(args []string) resp.Value {
	if len(args) != 2 {
		return resp.ErrorValue("ERR wrong number of arguments for 'set' command")
	}
	s.store.set(args[0], args[1])
	return resp.SimpleStringValue("OK")
}

func (s *Server) del(args []string) resp.Value {
	if len(args) == 0 {
		return resp.ErrorValue("ERR wrong number of arguments for 'del' command")
	}
	return resp.IntegerValue(int64(s.store.del(args...)))
}

func (s *Server) exists(args []string) resp.Value {
	if len(args) == 0 {
		return resp.ErrorValue("ERR wrong number of arguments for 'exists' command")
	}
	return resp.IntegerValue(int64(s.store.exists(args...)))
}

func (s *Server) keys(args []string) resp.Value {
	if len(args) != 1 {
		return resp.ErrorValue("ERR wrong number of arguments for 'keys' command")
	}
	matched := s.store.keys(args[0])
	items := make([]resp.Value, len(matched))
	for i, k := range matched {
		items[i] = resp.BulkStringValue(k)
	}
	return resp.ArrayValue(items...)
}
