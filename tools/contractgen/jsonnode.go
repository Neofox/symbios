package main

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"io"
)

// node is an order-preserving JSON value. Schema property order drives field
// order in generated code, so encoding/json maps are not sufficient.
type node struct {
	kind byte // '{', '[', '"', '0', 't', 'f', 'n'
	keys []string
	obj  map[string]*node
	arr  []*node
	str  string // string value, or raw number text
}

func parseNode(data []byte) (*node, error) {
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	n, err := readNode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); err != io.EOF {
		return nil, fmt.Errorf("trailing data after JSON value")
	}
	return n, nil
}

func readNode(dec *jsontext.Decoder) (*node, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch k := tok.Kind(); k {
	case '{':
		n := &node{kind: '{', obj: map[string]*node{}}
		for dec.PeekKind() != '}' {
			kt, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			key := kt.String()
			v, err := readNode(dec)
			if err != nil {
				return nil, err
			}
			if _, dup := n.obj[key]; dup {
				return nil, fmt.Errorf("duplicate key %q", key)
			}
			n.keys = append(n.keys, key)
			n.obj[key] = v
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return n, nil
	case '[':
		n := &node{kind: '['}
		for dec.PeekKind() != ']' {
			v, err := readNode(dec)
			if err != nil {
				return nil, err
			}
			n.arr = append(n.arr, v)
		}
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		return n, nil
	case '"', '0':
		return &node{kind: byte(k), str: tok.String()}, nil
	case 't', 'f', 'n':
		return &node{kind: byte(k)}, nil
	default:
		return nil, fmt.Errorf("unexpected token kind %q", k)
	}
}

func (n *node) get(key string) *node {
	if n == nil || n.kind != '{' {
		return nil
	}
	return n.obj[key]
}

func (n *node) has(key string) bool { return n.get(key) != nil }

func (n *node) getString(key string) string {
	v := n.get(key)
	if v == nil || v.kind != '"' {
		return ""
	}
	return v.str
}

func (n *node) strings() []string {
	if n == nil || n.kind != '[' {
		return nil
	}
	out := make([]string, 0, len(n.arr))
	for _, v := range n.arr {
		if v.kind == '"' {
			out = append(out, v.str)
		}
	}
	return out
}

// encode renders the node as JSON with stable two-space indentation,
// preserving key order. Used for TypeScript literal output.
func (n *node) encode(buf *bytes.Buffer, indent string) {
	switch n.kind {
	case '{':
		if len(n.keys) == 0 {
			buf.WriteString("{}")
			return
		}
		buf.WriteString("{\n")
		for i, k := range n.keys {
			buf.WriteString(indent + "  ")
			b, _ := jsontext.AppendQuote(nil, k)
			buf.Write(b)
			buf.WriteString(": ")
			n.obj[k].encode(buf, indent+"  ")
			if i < len(n.keys)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(indent + "}")
	case '[':
		if len(n.arr) == 0 {
			buf.WriteString("[]")
			return
		}
		buf.WriteString("[\n")
		for i, v := range n.arr {
			buf.WriteString(indent + "  ")
			v.encode(buf, indent+"  ")
			if i < len(n.arr)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(indent + "]")
	case '"':
		b, _ := jsontext.AppendQuote(nil, n.str)
		buf.Write(b)
	case '0':
		buf.WriteString(n.str)
	case 't':
		buf.WriteString("true")
	case 'f':
		buf.WriteString("false")
	case 'n':
		buf.WriteString("null")
	}
}
