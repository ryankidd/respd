package resp

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

// encode is a helper that serializes a single value to its wire bytes.
func encode(t *testing.T, v Value) string {
	t.Helper()
	var buf bytes.Buffer
	if err := NewWriter(&buf).WriteValue(v); err != nil {
		t.Fatalf("WriteValue(%+v): %v", v, err)
	}
	return buf.String()
}

func TestWriteWireFormat(t *testing.T) {
	cases := []struct {
		name string
		val  Value
		want string
	}{
		{"simple string", SimpleStringValue("OK"), "+OK\r\n"},
		{"error", ErrorValue("ERR bad"), "-ERR bad\r\n"},
		{"integer", IntegerValue(1000), ":1000\r\n"},
		{"negative integer", IntegerValue(-42), ":-42\r\n"},
		{"bulk string", BulkStringValue("hello"), "$5\r\nhello\r\n"},
		{"empty bulk string", BulkStringValue(""), "$0\r\n\r\n"},
		{"null bulk string", NullBulkString(), "$-1\r\n"},
		{"null array", NullArray(), "*-1\r\n"},
		{"empty array", ArrayValue(), "*0\r\n"},
		{
			"array of bulk strings",
			ArrayValue(BulkStringValue("ECHO"), BulkStringValue("hi")),
			"*2\r\n$4\r\nECHO\r\n$2\r\nhi\r\n",
		},
		{
			"heterogeneous array",
			ArrayValue(IntegerValue(1), SimpleStringValue("two"), NullBulkString()),
			"*3\r\n:1\r\n+two\r\n$-1\r\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := encode(t, tc.val); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReadValue(t *testing.T) {
	cases := []struct {
		name string
		wire string
		want Value
	}{
		{"simple string", "+OK\r\n", SimpleStringValue("OK")},
		{"error", "-ERR bad\r\n", ErrorValue("ERR bad")},
		{"integer", ":1000\r\n", IntegerValue(1000)},
		{"negative integer", ":-42\r\n", IntegerValue(-42)},
		{"bulk string", "$5\r\nhello\r\n", BulkStringValue("hello")},
		{"empty bulk string", "$0\r\n\r\n", BulkStringValue("")},
		{"null bulk string", "$-1\r\n", NullBulkString()},
		{"null array", "*-1\r\n", NullArray()},
		{"empty array", "*0\r\n", ArrayValue()},
		{
			"array of bulk strings",
			"*2\r\n$4\r\nECHO\r\n$2\r\nhi\r\n",
			ArrayValue(BulkStringValue("ECHO"), BulkStringValue("hi")),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewReader(strings.NewReader(tc.wire)).ReadValue()
			if err != nil {
				t.Fatalf("ReadValue: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestRoundTrip encodes each value, decodes the bytes back, and checks the
// result is identical to the original.
func TestRoundTrip(t *testing.T) {
	values := []Value{
		SimpleStringValue("OK"),
		ErrorValue("WRONGTYPE operation against a key"),
		IntegerValue(0),
		IntegerValue(-9223372036854775808),
		BulkStringValue("binary\x00\r\nsafe"),
		BulkStringValue(""),
		NullBulkString(),
		NullArray(),
		ArrayValue(),
		ArrayValue(BulkStringValue("SET"), BulkStringValue("k"), BulkStringValue("v")),
		ArrayValue(IntegerValue(1), ArrayValue(SimpleStringValue("nested"), NullBulkString())),
	}

	for _, v := range values {
		var buf bytes.Buffer
		if err := NewWriter(&buf).WriteValue(v); err != nil {
			t.Fatalf("WriteValue(%+v): %v", v, err)
		}
		got, err := NewReader(&buf).ReadValue()
		if err != nil {
			t.Fatalf("ReadValue after encoding %+v: %v", v, err)
		}
		if !reflect.DeepEqual(got, v) {
			t.Errorf("round trip mismatch: got %+v, want %+v", got, v)
		}
	}
}

// TestPipelinedReads verifies that several values concatenated on one stream
// are decoded in order from a single Reader.
func TestPipelinedReads(t *testing.T) {
	wire := "+PONG\r\n" + ":7\r\n" + "$3\r\nabc\r\n" +
		"*2\r\n$4\r\nECHO\r\n$2\r\nhi\r\n" + "$-1\r\n"
	want := []Value{
		SimpleStringValue("PONG"),
		IntegerValue(7),
		BulkStringValue("abc"),
		ArrayValue(BulkStringValue("ECHO"), BulkStringValue("hi")),
		NullBulkString(),
	}

	r := NewReader(strings.NewReader(wire))
	for i, w := range want {
		got, err := r.ReadValue()
		if err != nil {
			t.Fatalf("value %d: ReadValue: %v", i, err)
		}
		if !reflect.DeepEqual(got, w) {
			t.Errorf("value %d: got %+v, want %+v", i, got, w)
		}
	}
	if _, err := r.ReadValue(); err != io.EOF {
		t.Errorf("expected io.EOF after last value, got %v", err)
	}
}

func TestReadErrors(t *testing.T) {
	cases := []struct {
		name string
		wire string
		want error
	}{
		{"unterminated line", "+OK\n", ErrInvalidSyntax},
		{"bad integer", ":notanumber\r\n", ErrInvalidSyntax},
		{"unknown type byte", "?nope\r\n", ErrInvalidSyntax},
		{"bulk wrong terminator", "$3\r\nabcXX", ErrInvalidSyntax},
		{"negative bulk length", "$-2\r\n", ErrInvalidSyntax},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewReader(strings.NewReader(tc.wire)).ReadValue()
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("got %v, want wrapping %v", err, tc.want)
			}
		})
	}
}

func TestReadTruncated(t *testing.T) {
	// A bulk string that promises 5 bytes but delivers fewer must report an
	// unexpected EOF rather than succeeding or panicking.
	_, err := NewReader(strings.NewReader("$5\r\nhi")).ReadValue()
	if err != io.ErrUnexpectedEOF {
		t.Errorf("got %v, want io.ErrUnexpectedEOF", err)
	}
}
