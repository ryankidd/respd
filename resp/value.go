// Package resp implements the Redis serialization protocol (RESP), the wire
// format used by Redis clients and servers. It provides an in-memory
// representation of RESP values along with a reader and writer that translate
// between that representation and the on-the-wire byte stream.
package resp

// Type identifies the RESP data type of a Value. The constant values are the
// leading bytes that prefix each type on the wire.
type Type byte

const (
	// SimpleString is a "+"-prefixed line, e.g. "+OK\r\n".
	SimpleString Type = '+'
	// Error is a "-"-prefixed line, e.g. "-ERR unknown command\r\n".
	Error Type = '-'
	// Integer is a ":"-prefixed signed 64-bit integer, e.g. ":42\r\n".
	Integer Type = ':'
	// BulkString is a "$"-prefixed length-delimited binary-safe string.
	BulkString Type = '$'
	// Array is a "*"-prefixed sequence of values.
	Array Type = '*'
)

// Value is a single RESP value. The meaningful fields depend on Type:
//
//   - SimpleString, Error: Str holds the text.
//   - Integer:             Int holds the number.
//   - BulkString:          Str holds the bytes, or Null is true for a null
//     bulk string ("$-1\r\n").
//   - Array:               Array holds the elements, or Null is true for a
//     null array ("*-1\r\n").
type Value struct {
	Type  Type
	Str   string
	Int   int64
	Array []Value
	Null  bool
}

// SimpleStringValue returns a RESP simple string.
func SimpleStringValue(s string) Value {
	return Value{Type: SimpleString, Str: s}
}

// ErrorValue returns a RESP error.
func ErrorValue(s string) Value {
	return Value{Type: Error, Str: s}
}

// IntegerValue returns a RESP integer.
func IntegerValue(n int64) Value {
	return Value{Type: Integer, Int: n}
}

// BulkStringValue returns a RESP bulk string carrying s.
func BulkStringValue(s string) Value {
	return Value{Type: BulkString, Str: s}
}

// NullBulkString returns the RESP null bulk string ("$-1\r\n").
func NullBulkString() Value {
	return Value{Type: BulkString, Null: true}
}

// ArrayValue returns a RESP array holding the given elements. Calling it with
// no arguments yields an empty (non-null) array.
func ArrayValue(items ...Value) Value {
	if items == nil {
		items = []Value{}
	}
	return Value{Type: Array, Array: items}
}

// NullArray returns the RESP null array ("*-1\r\n").
func NullArray() Value {
	return Value{Type: Array, Null: true}
}
