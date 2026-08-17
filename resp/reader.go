package resp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// ErrInvalidSyntax is returned when the input does not conform to RESP framing,
// for example a line that is not terminated by CRLF or a length that is not a
// valid integer.
var ErrInvalidSyntax = errors.New("resp: invalid syntax")

// maxBulkLength bounds the declared size of a bulk string so that a malformed
// or hostile length prefix cannot cause an unbounded allocation.
const maxBulkLength = 512 * 1024 * 1024 // 512 MiB

// Reader decodes RESP values from an underlying stream.
type Reader struct {
	br *bufio.Reader
}

// NewReader returns a Reader that decodes values from r.
func NewReader(r io.Reader) *Reader {
	return &Reader{br: bufio.NewReader(r)}
}

// ReadValue decodes a single RESP value. It returns io.EOF if the stream ends
// cleanly before a value begins, and io.ErrUnexpectedEOF if the stream ends
// partway through one.
func (r *Reader) ReadValue() (Value, error) {
	prefix, err := r.br.ReadByte()
	if err != nil {
		return Value{}, err
	}

	switch Type(prefix) {
	case SimpleString:
		line, err := r.readLine()
		if err != nil {
			return Value{}, err
		}
		return SimpleStringValue(string(line)), nil

	case Error:
		line, err := r.readLine()
		if err != nil {
			return Value{}, err
		}
		return ErrorValue(string(line)), nil

	case Integer:
		n, err := r.readInt()
		if err != nil {
			return Value{}, err
		}
		return IntegerValue(n), nil

	case BulkString:
		return r.readBulkString()

	case Array:
		return r.readArray()

	default:
		return Value{}, fmt.Errorf("%w: unknown type byte %q", ErrInvalidSyntax, prefix)
	}
}

// readLine reads up to and including the next CRLF and returns the bytes
// preceding it. A bare CR or LF is rejected as invalid framing.
func (r *Reader) readLine() ([]byte, error) {
	line, err := r.br.ReadBytes('\n')
	if err != nil {
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	if len(line) < 2 || line[len(line)-2] != '\r' {
		return nil, fmt.Errorf("%w: line not terminated by CRLF", ErrInvalidSyntax)
	}
	return line[:len(line)-2], nil
}

// readInt reads a CRLF-terminated line and parses it as a signed integer.
func (r *Reader) readInt() (int64, error) {
	line, err := r.readLine()
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(string(line), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid integer %q", ErrInvalidSyntax, line)
	}
	return n, nil
}

func (r *Reader) readBulkString() (Value, error) {
	n, err := r.readInt()
	if err != nil {
		return Value{}, err
	}
	if n < 0 {
		if n == -1 {
			return NullBulkString(), nil
		}
		return Value{}, fmt.Errorf("%w: invalid bulk length %d", ErrInvalidSyntax, n)
	}
	if n > maxBulkLength {
		return Value{}, fmt.Errorf("%w: bulk length %d exceeds limit", ErrInvalidSyntax, n)
	}

	// n bytes of payload followed by a trailing CRLF.
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(r.br, buf); err != nil {
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return Value{}, io.ErrUnexpectedEOF
		}
		return Value{}, err
	}
	if buf[n] != '\r' || buf[n+1] != '\n' {
		return Value{}, fmt.Errorf("%w: bulk string not terminated by CRLF", ErrInvalidSyntax)
	}
	return BulkStringValue(string(buf[:n])), nil
}

func (r *Reader) readArray() (Value, error) {
	n, err := r.readInt()
	if err != nil {
		return Value{}, err
	}
	if n < 0 {
		if n == -1 {
			return NullArray(), nil
		}
		return Value{}, fmt.Errorf("%w: invalid array length %d", ErrInvalidSyntax, n)
	}

	items := make([]Value, n)
	for i := int64(0); i < n; i++ {
		v, err := r.ReadValue()
		if err != nil {
			if err == io.EOF {
				return Value{}, io.ErrUnexpectedEOF
			}
			return Value{}, err
		}
		items[i] = v
	}
	return ArrayValue(items...), nil
}
