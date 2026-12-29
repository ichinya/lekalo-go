// Package wire implements the one-request stdin/stdout runtime protocol.
package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

const Protocol = "lekalo/runtime/v1"
const MaxInput = 8 << 20

type Object = map[string]any
type Handler func(Object) (any, error)

func Run(handler Handler, failure int) {
	if err := Serve(os.Stdin, os.Stdout, handler); err != nil {
		if failure == 1 {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(failure)
	}
}

func Serve(in io.Reader, out io.Writer, handler Handler) error {
	data, err := io.ReadAll(io.LimitReader(in, MaxInput+1))
	if err != nil || len(data) > MaxInput {
		return errors.New("request limit")
	}
	if !utf8.Valid(data) || !validStringsAndDepth(data) {
		return errors.New("invalid request")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var req Object
	if err := decoder.Decode(&req); err != nil {
		return err
	}
	if len(bytes.Trim(data[decoder.InputOffset():], " \t\r\n")) != 0 || req["protocol"] != Protocol {
		return errors.New("request envelope")
	}
	result, err := handler(req)
	if err != nil {
		return err
	}
	encoded, err := Encode(Object{"protocol": Protocol, "request_id": req["request_id"], "result": result})
	if err != nil {
		return err
	}
	_, err = out.Write(encoded)
	return err
}

// encoding/json silently replaces unpaired UTF-16 surrogates and permits
// much deeper nesting than the runtime protocol. Check before decoding.
func validStringsAndDepth(b []byte) bool {
	inString := false
	depth := 0
	for i := 0; i < len(b); i++ {
		if b[i] == '"' {
			inString = !inString
			continue
		}
		if !inString {
			switch b[i] {
			case '[', '{':
				depth++
				if depth >= 128 {
					return false
				}
			case ']', '}':
				depth--
			}
			continue
		}
		if b[i] != '\\' {
			continue
		}
		i++
		if i+4 >= len(b) || b[i] != 'u' || (b[i+1]|32) != 'd' {
			continue
		}
		switch b[i+2] | 32 {
		case '8', '9', 'a', 'b':
			if i+10 >= len(b) || b[i+5] != '\\' || b[i+6] != 'u' || (b[i+7]|32) != 'd' || (b[i+8]|32) < 'c' || (b[i+8]|32) > 'f' {
				return false
			}
			i += 10
		case 'c', 'd', 'e', 'f':
			return false
		}
	}
	return true
}

// Generated Go string literals and the evidence budget use compact UTF-8
// JSON. Even Unicode line separators must retain their original bytes.
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	data := buf.Bytes()[:buf.Len()-1]
	if !bytes.Contains(data, []byte(`\u202`)) {
		return data, nil
	}
	dst := data[:0]
	for i := 0; i < len(data); i++ {
		if data[i] == '\\' && i+1 < len(data) {
			if i+6 <= len(data) && string(data[i+1:i+5]) == "u202" && (data[i+5] == '8' || data[i+5] == '9') {
				dst = utf8.AppendRune(dst, '\u2028'+rune(data[i+5]-'8'))
				i += 5
				continue
			}
			dst = append(dst, '\\')
			i++
		}
		dst = append(dst, data[i])
	}
	return dst, nil
}
