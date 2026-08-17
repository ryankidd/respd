package resp

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
)

// Writer encodes RESP values onto an underlying stream.
type Writer struct {
	bw *bufio.Writer
}

// NewWriter returns a Writer that encodes values to w.
func NewWriter(w io.Writer) *Writer {
	return &Writer{bw: bufio.NewWriter(w)}
}

// WriteValue encodes v and flushes it to the underlying stream.
func (w *Writer) WriteValue(v Value) error {
	if err := w.encode(v); err != nil {
		return err
	}
	return w.bw.Flush()
}

func (w *Writer) encode(v Value) error {
	switch v.Type {
	case SimpleString:
		return w.writeLine(SimpleString, v.Str)

	case Error:
		return w.writeLine(Error, v.Str)

	case Integer:
		return w.writeLine(Integer, strconv.FormatInt(v.Int, 10))

	case BulkString:
		if v.Null {
			_, err := w.bw.WriteString("$-1\r\n")
			return err
		}
		if err := w.writeLine(BulkString, strconv.Itoa(len(v.Str))); err != nil {
			return err
		}
		if _, err := w.bw.WriteString(v.Str); err != nil {
			return err
		}
		_, err := w.bw.WriteString("\r\n")
		return err

	case Array:
		if v.Null {
			_, err := w.bw.WriteString("*-1\r\n")
			return err
		}
		if err := w.writeLine(Array, strconv.Itoa(len(v.Array))); err != nil {
			return err
		}
		for _, item := range v.Array {
			if err := w.encode(item); err != nil {
				return err
			}
		}
		return nil

	default:
		return fmt.Errorf("resp: cannot encode unknown type %q", byte(v.Type))
	}
}

// writeLine emits a type-prefixed, CRLF-terminated line.
func (w *Writer) writeLine(t Type, s string) error {
	if err := w.bw.WriteByte(byte(t)); err != nil {
		return err
	}
	if _, err := w.bw.WriteString(s); err != nil {
		return err
	}
	_, err := w.bw.WriteString("\r\n")
	return err
}
