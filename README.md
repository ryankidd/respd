# respd

A small key/value server that speaks the Redis serialization protocol (RESP).

`respd` implements the RESP wire format — simple strings, errors, integers, bulk
strings, and arrays — and serves it over TCP, so ordinary Redis clients such as
`redis-cli` can connect to it. It is written against the protocol rather than
against any particular client.

## Status

Early. The protocol codec is complete, and the server answers `PING`, `ECHO`,
`GET`, `SET`, `DEL`, `EXISTS`, and `KEYS` over a shared in-memory keyspace.
Each connection is served in its own goroutine, and the keyspace is guarded by
a mutex so concurrent clients see a consistent view. Command dispatch is
structured so the transport layer stays fixed as more commands are added.

## Build and run

```sh
go build -o respd .
./respd            # listens on :6380 by default
./respd -addr :7000
```

## Connect

With `redis-cli` pointed at the server's port:

```sh
redis-cli -p 6380 ping
# PONG
redis-cli -p 6380 ping "hello there"
# "hello there"
redis-cli -p 6380 echo world
# "world"

redis-cli -p 6380 set user:1 alice
# OK
redis-cli -p 6380 get user:1
# "alice"
redis-cli -p 6380 exists user:1 user:2
# (integer) 1
redis-cli -p 6380 del user:1
# (integer) 1
redis-cli -p 6380 keys user:*
# 1) "user:1"
```

Any command the server does not recognize returns a RESP error.

## Test

```sh
go test ./...
```

The `resp` package tests drive the reader and writer directly with round-trip
encode/decode cases, including the null bulk string and null array. The `server`
package tests exercise every command over a real loopback connection, including
a concurrent multi-client SET/GET cycle designed to surface data races under
the race detector (`go test -race`).

## Layout

- `resp/` — the RESP reader and writer, and the `Value` type they exchange.
- `server/` — the TCP listener, connection loop, and command dispatch.
- `main.go` — the command-line entry point.
