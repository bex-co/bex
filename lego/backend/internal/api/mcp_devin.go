/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// How Devin's MCP server reads a POST, which /mcp/cloud-agents follows as a
// coding-agent surface does (ADR047, ADR094 D1; w37/085, w37/m1154). That
// server, read live on mcp.deepwiki.com (the server mcp.devin.ai runs), is
// the Python MCP SDK's 2.x streamable-HTTP transport under pydantic 2.12:
// the SDK's 2.3.0 release answers every row w37/m1154/t001 posted as it
// does. Its transport reads a body in this order
// (server/streamable_http.py _handle_post_request), before any header but
// Accept and Content-Type:
//
//   - pydantic-core's JSON parser (jiter) reads the body, and one it cannot
//     read answers HTTP 400, id null, -32700 "Parse error: <jiter's words>";
//   - the union of the four JSON-RPC models validates it, and a message none
//     of them holds answers HTTP 400, id null, -32602 "Validation error:
//     <pydantic's words>";
//   - a notification, a response or an error is acknowledged with 202;
//   - a request meets its method's request model, which refuses params it
//     does not hold with -32602 "Invalid request parameters", and a method
//     the server does not serve answers -32601 "Method not found".
//
// Python's json, and so jiter, keeps the last of two members with one name,
// where the first stood, and pydantic reads a member by its exact name and
// ignores the rest. Its headers come first (routeDevinPost).

// pyKind is the Python type jiter makes of a JSON value.
type pyKind uint8

const (
	pyNone pyKind = iota
	pyBool
	pyInt
	pyFloat
	pyStr
	pyList
	pyDict
)

// pyTypeNames are the names pydantic's errors give each type as input_type.
var pyTypeNames = [...]string{pyNone: "NoneType", pyBool: "bool", pyInt: "int", pyFloat: "float", pyStr: "str", pyList: "list", pyDict: "dict"}

// pyValue is a JSON value as jiter hands it to Python: an integer of any
// size up to Python's 4,300 digits, a float that may be inf or nan, a str of
// whole characters, and a dict in the order its keys first came.
type pyValue struct {
	kind  pyKind
	truth bool
	text  string // an int's digits, or a str
	num   float64
	items []*pyValue
	keys  []string
	byKey map[string]*pyValue
	raw   []byte // the value as the body spells it
}

// member is a dict's value under key, as pydantic reads it: by its exact
// name.
func (v *pyValue) member(key string) (*pyValue, bool) {
	if v == nil || v.kind != pyDict {
		return nil, false
	}
	m, ok := v.byKey[key]
	return m, ok
}

// null reports a member that is missing or None, which pydantic reads as a
// field's default of None.
func (v *pyValue) null() bool { return v == nil || v.kind == pyNone }

// jiterError is jiter's refusal of a body: its words, and the byte it names,
// len(body) past the body's end.
type jiterError struct {
	words string
	at    int
}

// message is the refusal as pydantic-core writes it, with the line and the
// column jiter's LinePosition counts: one past the byte, from its line's
// start, or the body's length past its end.
func (e *jiterError) message(body []byte) string {
	line, start := 1, 0
	for i, c := range body {
		if c == '\n' {
			line, start = line+1, i+1
		}
		if i == e.at {
			return fmt.Sprintf("%s at line %d column %d", e.words, line, i+1-start)
		}
	}
	return fmt.Sprintf("%s at line %d column %d", e.words, line, len(body)-start)
}

const (
	// jiterDepthLimit is how deep jiter nests arrays and objects: one deeper
	// that holds anything is refused at its first value.
	jiterDepthLimit = 200
	// pyIntMaxLength is Python's int_max_str_digits, which jiter holds an
	// integer's text to, its sign included.
	pyIntMaxLength = 4300
)

// jiter reads a body as pydantic-core's from_json does, with its defaults:
// NaN, Infinity and -Infinity read as floats, and a number past a float64's
// range as an infinity. With python set it reads text as Python's json.loads
// does instead, for the verdict alone (pyJSONLoads).
type jiter struct {
	data   []byte
	python bool
}

func parsePyJSON(body []byte) (*pyValue, *jiterError) {
	return jiter{data: body}.parse()
}

func (p jiter) parse() (*pyValue, *jiterError) {
	v, end, err := p.value(p.skip(0), 0)
	if err != nil {
		return nil, err
	}
	if end = p.skip(end); end < len(p.data) {
		return nil, &jiterError{"trailing characters", end}
	}
	return v, nil
}

func (p jiter) skip(i int) int {
	for i < len(p.data) && strings.IndexByte(" \t\n\r", p.data[i]) >= 0 {
		i++
	}
	return i
}

func (p jiter) eof(what string) *jiterError {
	return &jiterError{"EOF while parsing " + what, len(p.data)}
}

// value reads the value at i, inside depth arrays and objects.
func (p jiter) value(i, depth int) (*pyValue, int, *jiterError) {
	if i >= len(p.data) {
		return nil, 0, p.eof("a value")
	}
	switch c := p.data[i]; {
	case p.python && (c == '{' || c == '[') && depth >= pyJSONDepthLimit:
		return nil, 0, &jiterError{"maximum recursion depth exceeded", i}
	case c == '{':
		return p.object(i, depth+1)
	case c == '[':
		return p.array(i, depth+1)
	case c == '"':
		s, end, err := p.str(i)
		if err != nil {
			return nil, 0, err
		}
		return &pyValue{kind: pyStr, text: s, raw: p.data[i:end]}, end, nil
	case c == '-' || '0' <= c && c <= '9':
		return p.number(i)
	}
	ident, ok := jiterIdents[p.data[i]]
	if !ok {
		return nil, 0, &jiterError{"expected value", i}
	}
	end, err := p.ident(i, ident.word)
	if err != nil {
		return nil, 0, err
	}
	v := ident.value
	v.raw = p.data[i:end]
	return &v, end, nil
}

// jiterIdents are the words jiter reads as values, by their first byte.
var jiterIdents = map[byte]struct {
	word  string
	value pyValue
}{
	't': {"true", pyValue{kind: pyBool, truth: true}}, 'f': {"false", pyValue{kind: pyBool}}, 'n': {"null", pyValue{kind: pyNone}},
	'N': {"NaN", pyValue{kind: pyFloat, num: math.NaN()}}, 'I': {"Infinity", pyValue{kind: pyFloat, num: math.Inf(1)}},
}

// ident reads word, whose first byte is at i.
func (p jiter) ident(i int, word string) (int, *jiterError) {
	for k := 1; k < len(word); k++ {
		switch {
		case i+k >= len(p.data):
			return 0, p.eof("a value")
		case p.data[i+k] != word[k]:
			return 0, &jiterError{"expected ident", i + k}
		}
	}
	return i + len(word), nil
}

func (p jiter) number(start int) (*pyValue, int, *jiterError) {
	data, i := p.data, start
	if data[i] == '-' {
		i++
		if i >= len(data) {
			return nil, 0, p.eof("a value")
		}
		if data[i] == 'I' {
			end, err := p.ident(i, "Infinity")
			if err != nil {
				return nil, 0, err
			}
			return &pyValue{kind: pyFloat, num: math.Inf(-1), raw: data[start:end]}, end, nil
		}
	}
	digit := func(i int) bool { return i < len(data) && '0' <= data[i] && data[i] <= '9' }
	digits := func(i int) (int, *jiterError) {
		switch {
		case i >= len(data):
			return 0, p.eof("a value")
		case !digit(i):
			return 0, &jiterError{"invalid number", i}
		}
		for digit(i) {
			i++
		}
		return i, nil
	}
	var err *jiterError
	if data[i] == '0' {
		if i++; digit(i) {
			return nil, 0, &jiterError{"invalid number", i}
		}
	} else if i, err = digits(i); err != nil {
		return nil, 0, err
	}
	float := false
	if i < len(data) && data[i] == '.' {
		if i, err = digits(i + 1); err != nil {
			return nil, 0, err
		}
		float = true
	}
	if i < len(data) && (data[i] == 'e' || data[i] == 'E') {
		i++
		if i < len(data) && (data[i] == '+' || data[i] == '-') {
			i++
		}
		if i, err = digits(i); err != nil {
			return nil, 0, err
		}
		float = true
	}
	text := string(data[start:i])
	if float {
		f, _ := strconv.ParseFloat(text, 64) // ±Inf past range, as jiter reads it
		return &pyValue{kind: pyFloat, num: f, raw: data[start:i]}, i, nil
	}
	length := len(text)
	if p.python && text[0] == '-' {
		length-- // Python counts no sign
	}
	if length > pyIntMaxLength {
		return nil, 0, &jiterError{"number out of range", min(i, start+pyIntMaxLength+1)}
	}
	if text == "-0" {
		text = "0"
	}
	return &pyValue{kind: pyInt, text: text, raw: data[start:i]}, i, nil
}

// str reads the string whose quote is at i. Its bytes are checked as UTF-8
// once it ends, escapes decoded, and one that is not names the byte after
// the first one that is not, counted in the decoded string from its start.
func (p jiter) str(i int) (string, int, *jiterError) {
	data := p.data
	var out []byte
	for j := i + 1; ; {
		if j >= len(data) {
			return "", 0, p.eof("a string")
		}
		switch c := data[j]; {
		case c == '"' && p.python:
			return string(out), j + 1, nil
		case c == '"':
			for valid := 0; valid < len(out); {
				r, size := utf8.DecodeRune(out[valid:])
				if r == utf8.RuneError && size <= 1 {
					return "", 0, &jiterError{"invalid unicode code point", i + 1 + valid + 1}
				}
				valid += size
			}
			return string(out), j + 1, nil
		case c == '\\':
			if j++; j >= len(data) {
				return "", 0, p.eof("a string")
			}
			if unescaped, ok := jiterEscapes[data[j]]; ok {
				out = append(out, unescaped)
			} else if data[j] == 'u' {
				r, end, err := p.escape(j)
				if err != nil {
					return "", 0, err
				}
				out, j = appendPyRune(out, r), end
			} else {
				return "", 0, &jiterError{"invalid escape", j}
			}
		case c < 0x20:
			return "", 0, &jiterError{"control character (\\u0000-\\u001F) found while parsing a string", j}
		default:
			out = append(out, c)
		}
		j++
	}
}

var jiterEscapes = map[byte]byte{'"': '"', '\\': '\\', '/': '/', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t'}

// escape reads the \u escape whose u is at j, and a surrogate pair's second
// half, and returns where its last hex digit is.
func (p jiter) escape(j int) (rune, int, *jiterError) {
	data := p.data
	n, j, err := p.hex4(j)
	switch {
	case err != nil:
		return 0, 0, err
	case p.python:
		// Python keeps a lone surrogate, and joins a high one to the low one
		// whose escape comes next.
		if 0xD800 <= n && n <= 0xDBFF && j+7 < len(data) && data[j+1] == '\\' && data[j+2] == 'u' {
			low, end, err := p.hex4(j + 2)
			switch {
			case err != nil:
				return 0, 0, err
			case 0xDC00 <= low && low <= 0xDFFF:
				return (n-0xD800)<<10 | (low - 0xDC00) + 0x10000, end, nil
			}
		}
		return n, j, nil
	case 0xDC00 <= n && n <= 0xDFFF:
		return 0, 0, &jiterError{"lone leading surrogate in hex escape", j}
	case n < 0xD800 || n > 0xDBFF:
		return n, j, nil
	}
	switch {
	case j+3 <= len(data) && data[j+1] == '\\' && data[j+2] == 'u':
		low, end, err := p.hex4(j + 2)
		switch {
		case err != nil:
			return 0, 0, err
		case low < 0xDC00 || low > 0xDFFF:
			return 0, 0, &jiterError{"lone leading surrogate in hex escape", end}
		}
		return (n-0xD800)<<10 | (low - 0xDC00) + 0x10000, end, nil
	case j+3 <= len(data) && data[j+1] == '\\':
		return 0, 0, &jiterError{"unexpected end of hex escape", j + 2}
	case j+3 <= len(data) || j+1 < len(data) && data[j+1] != '\\':
		return 0, 0, &jiterError{"unexpected end of hex escape", j + 1}
	}
	return 0, 0, p.eof("a string")
}

// hex4 reads the four hex digits after j, and returns where the last is.
func (p jiter) hex4(j int) (rune, int, *jiterError) {
	if j+5 > len(p.data) {
		return 0, 0, p.eof("a string")
	}
	var n rune
	for k := j + 1; k <= j+4; k++ {
		d := strings.IndexByte("0123456789abcdefABCDEF", p.data[k])
		switch {
		case d < 0:
			return 0, 0, &jiterError{"invalid escape", k}
		case d > 15:
			d -= 6
		}
		n = n<<4 | rune(d)
	}
	return n, j + 4, nil
}

func (p jiter) array(start, depth int) (*pyValue, int, *jiterError) {
	v := &pyValue{kind: pyList}
	i := p.skip(start + 1)
	switch {
	case i >= len(p.data):
		return nil, 0, p.eof("a list")
	case p.data[i] == ']':
		v.raw = p.data[start : i+1]
		return v, i + 1, nil
	case depth > jiterDepthLimit && !p.python:
		return nil, 0, &jiterError{"recursion limit exceeded", i}
	}
	for {
		item, end, err := p.value(i, depth)
		if err != nil {
			return nil, 0, err
		}
		v.items = append(v.items, item)
		switch i = p.skip(end); {
		case i >= len(p.data):
			return nil, 0, p.eof("a list")
		case p.data[i] == ']':
			v.raw = p.data[start : i+1]
			return v, i + 1, nil
		case p.data[i] != ',':
			return nil, 0, &jiterError{"expected `,` or `]`", i}
		}
		switch i = p.skip(i + 1); {
		case i >= len(p.data):
			return nil, 0, p.eof("a value")
		case p.data[i] == ']':
			return nil, 0, &jiterError{"trailing comma", i}
		}
	}
}

func (p jiter) object(start, depth int) (*pyValue, int, *jiterError) {
	v := &pyValue{kind: pyDict, byKey: map[string]*pyValue{}}
	i := p.skip(start + 1)
	switch {
	case i >= len(p.data):
		return nil, 0, p.eof("an object")
	case p.data[i] == '}':
		v.raw = p.data[start : i+1]
		return v, i + 1, nil
	}
	for {
		if p.data[i] != '"' {
			return nil, 0, &jiterError{"key must be a string", i}
		}
		key, end, err := p.str(i)
		if err != nil {
			return nil, 0, err
		}
		switch i = p.skip(end); {
		case i >= len(p.data):
			return nil, 0, p.eof("an object")
		case p.data[i] != ':':
			return nil, 0, &jiterError{"expected `:`", i}
		}
		if i = p.skip(i + 1); len(v.keys) == 0 && depth > jiterDepthLimit && !p.python {
			return nil, 0, &jiterError{"recursion limit exceeded", i}
		}
		member, end, err := p.value(i, depth)
		if err != nil {
			return nil, 0, err
		}
		if _, ok := v.byKey[key]; !ok {
			v.keys = append(v.keys, key)
		}
		v.byKey[key] = member
		switch i = p.skip(end); {
		case i >= len(p.data):
			return nil, 0, p.eof("an object")
		case p.data[i] == '}':
			v.raw = p.data[start : i+1]
			return v, i + 1, nil
		case p.data[i] != ',':
			return nil, 0, &jiterError{"expected `,` or `}`", i}
		}
		switch i = p.skip(i + 1); {
		case i >= len(p.data):
			return nil, 0, p.eof("a value")
		case p.data[i] == '}':
			return nil, 0, &jiterError{"trailing comma", i}
		}
	}
}

// repr is Python's repr of the value.
func (v *pyValue) repr() string {
	var b strings.Builder
	v.writeRepr(&b)
	return b.String()
}

func (v *pyValue) writeRepr(b *strings.Builder) {
	switch v.kind {
	case pyNone:
		b.WriteString("None")
	case pyBool:
		if v.truth {
			b.WriteString("True")
		} else {
			b.WriteString("False")
		}
	case pyInt:
		b.WriteString(v.text)
	case pyFloat:
		b.WriteString(pyFloatRepr(v.num))
	case pyStr:
		b.WriteString(pythonRepr(v.text))
	case pyList:
		b.WriteByte('[')
		for i, item := range v.items {
			if i > 0 {
				b.WriteString(", ")
			}
			item.writeRepr(b)
		}
		b.WriteByte(']')
	case pyDict:
		b.WriteByte('{')
		for i, key := range v.keys {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(pythonRepr(key) + ": ")
			v.byKey[key].writeRepr(b)
		}
		b.WriteByte('}')
	}
}

// pyFloatRepr is Python's repr of f: the shortest digits that read back as
// f, in positional notation from 1e-4 to below 1e16, with ".0" when it has no
// fraction, and otherwise in exponent notation, its exponent signed and of
// at least two digits.
func pyFloatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
	sign, mantissa, _ := strings.Cut(mantissa, "-")
	if mantissa == "" {
		sign, mantissa = "", sign
	} else {
		sign = "-"
	}
	digits := strings.Replace(mantissa, ".", "", 1)
	e, _ := strconv.Atoi(exponent)
	switch point := e + 1; {
	case point <= -4 || point > 16:
		return fmt.Sprintf("%s%se%+03d", sign, mantissa, e)
	case point <= 0:
		return sign + "0." + strings.Repeat("0", -point) + digits
	case point >= len(digits):
		return sign + digits + strings.Repeat("0", point-len(digits)) + ".0"
	default:
		return sign + digits[:point] + "." + digits[point:]
	}
}

// pyCut is how pydantic-core writes an input's repr in an error: past 50
// bytes, its first 25 and its last 24, each cut back to whole characters,
// around "...".
func pyCut(s string) string {
	if len(s) <= 50 {
		return s
	}
	head, tail := 25, len(s)-24
	for !utf8.RuneStart(s[head]) {
		head--
	}
	for !utf8.RuneStart(s[tail]) {
		tail++
	}
	return s[:head] + "..." + s[tail:]
}

// pyLineError is one of pydantic's errors: where, its words and type, and the
// input it names.
type pyLineError struct {
	loc, words, kind string
	input            *pyValue
}

// devinMessageKind is what Devin's transport reads a message as.
type devinMessageKind uint8

const (
	devinUnread devinMessageKind = iota
	devinRequest
	devinNotification
	// devinResponse is a client's response or error.
	devinResponse
)

// devinUnionTitle is how pydantic names the union of the four models.
const devinUnionTitle = "union[JSONRPCRequest,JSONRPCNotification,JSONRPCResponse,JSONRPCError]"

// devinField is a field of one of the JSON-RPC models, as pydantic checks
// it in lax mode.
type devinField struct {
	name     string
	required bool
	check    func(loc string, v *pyValue) []pyLineError
}

func devinError(loc, words, kind string, v *pyValue) []pyLineError {
	return []pyLineError{{loc, words, kind, v}}
}

// devinModel checks v against a model's fields, in their order.
func devinModel(loc, model string, v *pyValue, fields []devinField) []pyLineError {
	if v.kind != pyDict {
		return devinError(loc, "Input should be a valid dictionary or instance of "+model, "model_type", v)
	}
	var errs []pyLineError
	for _, f := range fields {
		member, ok := v.byKey[f.name]
		switch {
		case ok:
			errs = append(errs, f.check(loc+"."+f.name, member)...)
		case f.required:
			errs = append(errs, devinError(loc+"."+f.name, "Field required", "missing", v)...)
		}
	}
	return errs
}

// The checks of the models' fields (mcp_types/jsonrpc.py).
var (
	devinVersion = devinField{"jsonrpc", true, func(loc string, v *pyValue) []pyLineError {
		if v.kind == pyStr && v.text == "2.0" {
			return nil
		}
		return devinError(loc, "Input should be '2.0'", "literal_error", v)
	}}
	devinMethod = devinField{"method", true, func(loc string, v *pyValue) []pyLineError {
		if v.kind == pyStr {
			return nil
		}
		return devinError(loc, "Input should be a valid string", "string_type", v)
	}}
	devinParams = devinField{"params", false, func(loc string, v *pyValue) []pyLineError {
		if v.kind == pyDict || v.kind == pyNone {
			return nil
		}
		return devinError(loc, "Input should be a valid dictionary", "dict_type", v)
	}}
	devinResult = devinField{"result", true, func(loc string, v *pyValue) []pyLineError {
		if v.kind == pyDict {
			return nil
		}
		return devinError(loc, "Input should be a valid dictionary", "dict_type", v)
	}}
	devinErrorData = devinField{"error", true, func(loc string, v *pyValue) []pyLineError {
		return devinModel(loc, "ErrorData", v, []devinField{
			{"code", true, func(loc string, v *pyValue) []pyLineError {
				if words, kind := pyLaxIntRefusal(v); kind != "" {
					return devinError(loc, words, kind, v)
				}
				return nil
			}},
			{"message", true, devinMethod.check},
		})
	}}
)

// devinID is RequestId, a strict int or a str, null too in an error.
func devinID(nullable bool) devinField {
	return devinField{"id", true, func(loc string, v *pyValue) []pyLineError {
		if v.kind == pyInt || v.kind == pyStr || nullable && v.kind == pyNone {
			return nil
		}
		return []pyLineError{{loc + ".int", "Input should be a valid integer", "int_type", v}, {loc + ".str", "Input should be a valid string", "string_type", v}}
	}}
}

// devinUnion is what the union of the four JSON-RPC models reads message
// as, and, for one none of them holds, every model's errors.
func devinUnion(message *pyValue) (devinMessageKind, []pyLineError) {
	request := devinModel("JSONRPCRequest", "JSONRPCRequest", message, []devinField{devinVersion, devinID(false), devinMethod, devinParams})
	if len(request) == 0 {
		return devinRequest, nil
	}
	notification := devinModel("JSONRPCNotification", "JSONRPCNotification", message, []devinField{devinVersion, devinMethod, devinParams})
	if len(notification) == 0 {
		return devinNotification, nil
	}
	response := devinModel("JSONRPCResponse", "JSONRPCResponse", message, []devinField{devinVersion, devinID(false), devinResult})
	failure := devinModel("JSONRPCError", "JSONRPCError", message, []devinField{devinVersion, devinID(true), devinErrorData})
	if len(response) == 0 || len(failure) == 0 {
		return devinResponse, nil
	}
	return devinUnread, slices.Concat(request, notification, response, failure)
}

// devinValidationError is the transport's words for a message the union
// does not hold.
func devinValidationError(errs []pyLineError) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Validation error: %d validation errors for %s", len(errs), devinUnionTitle)
	cut := map[*pyValue]string{} // most errors name the whole message
	for _, e := range errs {
		if _, ok := cut[e.input]; !ok {
			cut[e.input] = pyCut(e.input.repr())
		}
		fmt.Fprintf(&b, "\n%s\n  %s [type=%s, input_value=%s, input_type=%s]\n    For further information visit https://errors.pydantic.dev/2.12/v/%s",
			e.loc, e.words, e.kind, cut[e.input], pyTypeNames[e.input.kind], e.kind)
	}
	return b.String()
}

// pyLaxIntRefusal is pydantic's refusal of v as an int in lax mode, kind ""
// for one it reads: a bool, an int of any size, a float with no fraction
// strictly between -2^63 and 2^63, or a str devinIntString holds once
// trimmed of whitespace.
func pyLaxIntRefusal(v *pyValue) (words, kind string) {
	switch v.kind {
	case pyBool, pyInt:
		return "", ""
	case pyFloat:
		switch f := v.num; {
		case math.IsNaN(f) || math.IsInf(f, 0):
			return "Input should be a finite number", "finite_number"
		case f != math.Trunc(f):
			return "Input should be a valid integer, got a number with a fractional part", "int_from_float"
		case f <= math.MinInt64 || f >= math.MaxInt64:
			return "Unable to parse input string as an integer, exceeded maximum size", "int_parsing_size"
		}
		return "", ""
	case pyStr:
		if devinIntString.MatchString(strings.TrimSpace(v.text)) {
			return "", ""
		}
		return "Input should be a valid integer, unable to parse string as an integer", "int_parsing"
	}
	return "Input should be a valid integer", "int_type"
}

var devinIntString = regexp.MustCompile(`^[+-]?[0-9]+(_[0-9]+)*(\.0+)?$`)

// pyLaxBool reports a value pydantic reads as a bool in lax mode: a bool, 0
// or 1 as an int or a float, or a str naming one, in any case.
func pyLaxBool(v *pyValue) bool {
	switch v.kind {
	case pyBool:
		return true
	case pyInt:
		return v.text == "0" || v.text == "1"
	case pyFloat:
		return v.num == 0 || v.num == 1
	case pyStr:
		return slices.Contains(pyBoolWords, strings.ToLower(v.text))
	}
	return false
}

var pyBoolWords = []string{"0", "off", "f", "false", "n", "no", "1", "on", "t", "true", "y", "yes"}

// pyLaxFloat is the float pydantic reads v as in lax mode: a bool, an int, a
// float, or a str that holds one.
func pyLaxFloat(v *pyValue) (float64, bool) {
	switch v.kind {
	case pyBool:
		if v.truth {
			return 1, true
		}
		return 0, true
	case pyInt, pyStr:
		f, err := strconv.ParseFloat(strings.TrimSpace(v.text), 64)
		return f, err == nil || v.kind == pyInt
	case pyFloat:
		return v.num, true
	}
	return 0, false
}

// pySchema is a type of the Python SDK's request models, as pydantic
// validates a value against it in lax mode, for the verdict alone: the
// request model refuses all it does not hold in the same words.
type pySchema struct {
	kind     pySchemaKind
	nullable bool
	fields   []pySchemaField // a model's
	of       *pySchema       // a list's items or a dict's values
	members  []*pySchema     // a union's
	literals []string
	lo, hi   float64 // a float's bounds
}

type pySchemaKind uint8

const (
	pyAnyType pySchemaKind = iota
	pyStrType
	pyIntType
	pyBoolType
	pyFloatType
	pyLiteralType
	pyFileURLType
	pyListType
	pyDictType
	pyModelType
	pyUnionType
	pyJSONObjectType
)

type pySchemaField struct {
	name     string
	required bool
	schema   *pySchema
}

func pyReq(name string, s *pySchema) pySchemaField { return pySchemaField{name, true, s} }
func pyOpt(name string, s *pySchema) pySchemaField { return pySchemaField{name, false, s} }
func pyModelOf(fields ...pySchemaField) *pySchema {
	return &pySchema{kind: pyModelType, fields: fields}
}
func pyListOf(s *pySchema) *pySchema          { return &pySchema{kind: pyListType, of: s} }
func pyDictOf(s *pySchema) *pySchema          { return &pySchema{kind: pyDictType, of: s} }
func pyUnionOf(s ...*pySchema) *pySchema      { return &pySchema{kind: pyUnionType, members: s} }
func pyLiteralOf(s ...string) *pySchema       { return &pySchema{kind: pyLiteralType, literals: s} }
func pyNullable(s *pySchema) *pySchema        { n := *s; n.nullable = true; return &n }
func pyFloatBetween(lo, hi float64) *pySchema { return &pySchema{kind: pyFloatType, lo: lo, hi: hi} }

var (
	pyAnySchema  = &pySchema{kind: pyAnyType}
	pyStrSchema  = &pySchema{kind: pyStrType}
	pyIntSchema  = &pySchema{kind: pyIntType}
	pyBoolSchema = &pySchema{kind: pyBoolType}
	// pyJSONObject is the generated wire models' JSONObject, whose values are
	// of a type that names itself (JSONValue), which pydantic holds to its
	// depth limit.
	pyJSONObject       = &pySchema{kind: pyJSONObjectType}
	pyJSONObjectOrNone = pyNullable(pyJSONObject)
)

// pydanticDepthLimit is how many levels pydantic-core reads of a value of a
// type that names itself, and writes of a value of any type, before its
// recursion guard ends it: the value the first, and each it holds, a scalar
// too, one level below (read live on mcp.deepwiki.com on 2026-12-30,
// w37/104).
const pydanticDepthLimit = 256

// nestsWithin reports a value of at most depth levels, itself the first.
func (v *pyValue) nestsWithin(depth int) bool {
	past := func(held *pyValue) bool { return !held.nestsWithin(depth - 1) }
	return depth > 0 && !slices.ContainsFunc(v.items, past) &&
		!slices.ContainsFunc(v.keys, func(key string) bool { return past(v.byKey[key]) })
}

func (s *pySchema) holds(v *pyValue) bool {
	if v.kind == pyNone && (s.nullable || s.kind == pyAnyType) {
		return true
	}
	switch s.kind {
	case pyAnyType:
		return true
	case pyStrType:
		return v.kind == pyStr
	case pyIntType:
		_, refusal := pyLaxIntRefusal(v)
		return refusal == ""
	case pyBoolType:
		return pyLaxBool(v)
	case pyFloatType:
		// An unbounded float takes NaN, as pydantic's does; a bound refuses it.
		f, ok := pyLaxFloat(v)
		return ok && (f >= s.lo && f <= s.hi || math.IsNaN(f) && math.IsInf(s.lo, -1) && math.IsInf(s.hi, 1))
	case pyLiteralType:
		return v.kind == pyStr && slices.Contains(s.literals, v.text)
	case pyFileURLType:
		return v.kind == pyStr && pyFileURL(v.text)
	case pyListType:
		return v.kind == pyList && !slices.ContainsFunc(v.items, func(item *pyValue) bool { return !s.of.holds(item) })
	case pyDictType:
		if v.kind != pyDict {
			return false
		}
		for _, member := range v.byKey {
			if !s.of.holds(member) {
				return false
			}
		}
		return true
	case pyModelType:
		if v.kind != pyDict {
			return false
		}
		for _, f := range s.fields {
			member, ok := v.byKey[f.name]
			if ok && !f.schema.holds(member) || !ok && f.required {
				return false
			}
		}
		return true
	case pyJSONObjectType:
		return v.kind == pyDict && v.nestsWithin(pydanticDepthLimit)
	}
	return slices.ContainsFunc(s.members, func(m *pySchema) bool { return m.holds(v) })
}

// pyFileURL reports a str pydantic's FileUrl reads: a URL with the scheme
// file, once trimmed of the C0 controls and spaces around it, whose host,
// when it names one, holds no character a URL's host cannot.
func pyFileURL(s string) bool {
	s = strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
	scheme, rest, ok := strings.Cut(s, ":")
	if !ok || !strings.EqualFold(scheme, "file") {
		return false
	}
	rest = pyURLSpelling.Replace(rest)
	host, ok := strings.CutPrefix(rest, "//")
	if !ok {
		return true
	}
	if end := strings.IndexAny(host, "/?#"); end >= 0 {
		host = host[:end]
	}
	return !strings.ContainsAny(host, " #%/:<>?@[\\]^|\x7f") && !strings.ContainsFunc(host, func(r rune) bool { return r < ' ' })
}

// pyURLSpelling is how a URL parser reads a special URL's rest: without tabs
// and newlines, and with a backslash as a slash.
var pyURLSpelling = strings.NewReplacer("\t", "", "\n", "", "\r", "", `\`, "/")

// The Python SDK's request models of the methods bex serves, as Devin's
// server holds a request to both its wire model for the protocol era and
// its version-free one (mcp_types/_v2025_11_25 and mcp_types/_types.py,
// mcp_types/methods.py validate_client_request).
var (
	pyStrOrNone   = pyNullable(pyStrSchema)
	pyDictOrNone  = pyNullable(pyDictOf(pyAnySchema))
	pyResultMeta  = pyDictOrNone
	pyRequestMeta = pyNullable(pyModelOf(pyOpt("progressToken", pyUnionOf(pyStrSchema, pyIntSchema))))
	pyAnnotations = pyNullable(pyModelOf(
		pyOpt("audience", pyNullable(pyListOf(pyLiteralOf("user", "assistant")))),
		pyOpt("priority", pyNullable(pyFloatBetween(0, 1))),
		pyOpt("lastModified", pyStrOrNone),
	))
	pyIcons = pyNullable(pyListOf(pyModelOf(
		pyReq("src", pyStrSchema), pyOpt("mimeType", pyStrOrNone), pyOpt("sizes", pyNullable(pyListOf(pyStrSchema))),
		pyOpt("theme", pyNullable(pyLiteralOf("light", "dark"))),
	)))

	devinInitializeModel = pyModelOf(
		pyOpt("_meta", pyRequestMeta),
		pyReq("protocolVersion", pyStrSchema),
		pyReq("capabilities", pyModelOf(
			pyOpt("experimental", pyNullable(pyDictOf(pyDictOf(pyAnySchema)))),
			pyOpt("sampling", pyNullable(pyModelOf(pyOpt("context", pyDictOrNone), pyOpt("tools", pyDictOrNone)))),
			pyOpt("elicitation", pyNullable(pyModelOf(pyOpt("form", pyDictOrNone), pyOpt("url", pyDictOrNone)))),
			pyOpt("roots", pyNullable(pyModelOf(pyOpt("listChanged", pyNullable(pyBoolSchema))))),
			pyOpt("extensions", pyNullable(pyDictOf(pyDictOf(pyAnySchema)))),
			pyOpt("tasks", pyNullable(pyModelOf(
				pyOpt("list", pyDictOrNone), pyOpt("cancel", pyDictOrNone),
				pyOpt("requests", pyNullable(pyModelOf(
					pyOpt("elicitation", pyNullable(pyModelOf(pyOpt("create", pyDictOrNone)))),
					pyOpt("sampling", pyNullable(pyModelOf(pyOpt("createMessage", pyDictOrNone)))),
				))),
			))),
		)),
		pyReq("clientInfo", pyModelOf(
			pyReq("name", pyStrSchema), pyOpt("title", pyStrOrNone), pyReq("version", pyStrSchema),
			pyOpt("description", pyStrOrNone), pyOpt("websiteUrl", pyStrOrNone), pyOpt("icons", pyIcons),
		)),
	)
	devinPingModel = pyNullable(pyModelOf(pyOpt("_meta", pyRequestMeta)))
	devinListModel = pyNullable(pyModelOf(pyOpt("_meta", pyRequestMeta), pyOpt("cursor", pyStrOrNone)))

	// devinInputResponse is what Devin's server reads each input response of a
	// tools/call as: a sampling result, with tools or without, a roots
	// listing or an elicitation's answer (mcp_types InputResponse).
	devinInputResponse = func() *pySchema {
		content := func(kind string, fields ...pySchemaField) *pySchema {
			return pyModelOf(append([]pySchemaField{pyOpt("type", pyLiteralOf(kind)), pyOpt("annotations", pyAnnotations), pyOpt("_meta", pyResultMeta)}, fields...)...)
		}
		text := content("text", pyReq("text", pyStrSchema))
		image := content("image", pyReq("data", pyStrSchema), pyReq("mimeType", pyStrSchema))
		audio := content("audio", pyReq("data", pyStrSchema), pyReq("mimeType", pyStrSchema))
		toolUse := pyModelOf(pyOpt("type", pyLiteralOf("tool_use")), pyReq("name", pyStrSchema), pyReq("id", pyStrSchema),
			pyReq("input", pyDictOf(pyAnySchema)), pyOpt("_meta", pyResultMeta))
		link := content("resource_link", pyReq("name", pyStrSchema), pyOpt("title", pyStrOrNone), pyReq("uri", pyStrSchema),
			pyOpt("description", pyStrOrNone), pyOpt("mimeType", pyStrOrNone), pyOpt("size", pyNullable(pyIntSchema)), pyOpt("icons", pyIcons))
		contents := func(field string) *pySchema {
			return pyModelOf(pyReq("uri", pyStrSchema), pyOpt("mimeType", pyStrOrNone), pyOpt("_meta", pyResultMeta), pyReq(field, pyStrSchema))
		}
		embedded := content("resource", pyReq("resource", pyUnionOf(contents("text"), contents("blob"))))
		toolResult := pyModelOf(pyOpt("type", pyLiteralOf("tool_result")), pyReq("toolUseId", pyStrSchema),
			pyOpt("content", pyListOf(pyUnionOf(text, image, audio, link, embedded))), pyOpt("structuredContent", pyAnySchema),
			pyOpt("isError", pyNullable(pyBoolSchema)), pyOpt("_meta", pyResultMeta))
		block := pyUnionOf(text, image, audio, toolUse, toolResult)
		sampling := func(content *pySchema) *pySchema {
			return pyModelOf(pyOpt("_meta", pyResultMeta), pyReq("role", pyLiteralOf("user", "assistant")), pyReq("content", content),
				pyReq("model", pyStrSchema), pyOpt("stopReason", pyStrOrNone))
		}
		roots := pyModelOf(pyOpt("_meta", pyResultMeta), pyReq("roots", pyListOf(pyModelOf(
			pyReq("uri", &pySchema{kind: pyFileURLType}), pyOpt("name", pyStrOrNone), pyOpt("_meta", pyResultMeta)))))
		elicit := pyModelOf(pyOpt("_meta", pyResultMeta), pyReq("action", pyLiteralOf("accept", "decline", "cancel")),
			pyOpt("content", pyNullable(pyDictOf(pyNullable(pyUnionOf(pyStrSchema, pyIntSchema, pyFloatBetween(math.Inf(-1), math.Inf(1)), pyBoolSchema, pyListOf(pyStrSchema)))))))
		return pyUnionOf(sampling(pyUnionOf(text, image, audio)), sampling(pyUnionOf(block, pyListOf(block))), roots, elicit)
	}()

	// devinInputResponses are the inputResponses of a tools/call, a
	// prompts/get or a resources/read.
	devinInputResponses = pyOpt("inputResponses", pyNullable(pyDictOf(devinInputResponse)))

	devinCallModel = pyModelOf(
		pyReq("name", pyStrSchema),
		pyOpt("arguments", pyDictOrNone),
		pyOpt("_meta", pyRequestMeta),
		pyOpt("task", pyNullable(pyModelOf(pyOpt("ttl", pyNullable(pyIntSchema))))),
		devinInputResponses,
	)
)

// The methods Devin's server serves beyond initialize, ping and the tools,
// which /mcp/cloud-agents answers itself as that server answers them, with no
// prompt, resource or resource template to offer (w37/088, read live on
// mcp.deepwiki.com on 2026-12-30). FastMCP serves prompts/*, resources/list,
// resources/templates/list, resources/read and logging/setLevel, and has no
// handler for resources/subscribe, resources/unsubscribe or
// completion/complete, nor on the handshake transport for server/discover.
// Each request meets the Python SDK's request models in its order
// (server/runner.py ServerRunner._on_request): a requestState that
// is not null first on prompts/get and resources/read, as on tools/call; then
// the wire model; a method with no handler then answers -32601 "Method not
// found"; then the version-free model, which adds inputResponses to
// prompts/get and resources/read; then the handler, whose answers are FastMCP
// 4's (server/mixins/mcp_operations.py).
type devinOwnMethod struct {
	// model is the request models' params, nullable when they may be missing.
	model *pySchema
	// input reports a method whose requestState is refused first.
	input bool
	// answer is the handler's result or refusal; nil for a method FastMCP has
	// no handler for.
	answer func(params *pyValue) (json.RawMessage, *jsonrpc.Error)
}

var (
	// pyWireMeta is the wire model's _meta, which takes a null progressToken
	// that the version-free model refuses (mcp_types/_v2025_11_25 Meta).
	pyWireMeta           = pyNullable(pyModelOf(pyOpt("progressToken", pyNullable(pyUnionOf(pyStrSchema, pyIntSchema)))))
	pyStrDictOrNone      = pyNullable(pyDictOf(pyStrSchema))
	devinURIModel        = pyModelOf(pyReq("uri", pyStrSchema), pyOpt("_meta", pyWireMeta))
	devinGetPromptModel  = pyModelOf(pyReq("name", pyStrSchema), pyOpt("arguments", pyStrDictOrNone), pyOpt("_meta", pyRequestMeta), devinInputResponses)
	devinReadModel       = pyModelOf(pyReq("uri", pyStrSchema), pyOpt("_meta", pyRequestMeta), devinInputResponses)
	devinSetLevelModel   = pyModelOf(pyReq("level", pyLiteralOf("alert", "critical", "debug", "emergency", "error", "info", "notice", "warning")), pyOpt("_meta", pyRequestMeta))
	devinCompletionModel = pyModelOf(
		pyOpt("_meta", pyWireMeta),
		pyReq("argument", pyModelOf(pyReq("name", pyStrSchema), pyReq("value", pyStrSchema))),
		pyOpt("context", pyNullable(pyModelOf(pyOpt("arguments", pyStrDictOrNone)))),
		pyReq("ref", pyUnionOf(
			pyModelOf(pyReq("name", pyStrSchema), pyOpt("title", pyStrOrNone), pyReq("type", pyLiteralOf("ref/prompt"))),
			pyModelOf(pyReq("type", pyLiteralOf("ref/resource")), pyReq("uri", pyStrSchema)),
		)),
	)

	devinOwnMethods = map[string]devinOwnMethod{
		"prompts/list":             {model: devinListModel, answer: devinConstant(`{"prompts":[]}`)},
		"prompts/get":              {model: devinGetPromptModel, input: true, answer: devinUnknownPrompt},
		"resources/list":           {model: devinListModel, answer: devinConstant(`{"resources":[]}`)},
		"resources/templates/list": {model: devinListModel, answer: devinConstant(`{"resourceTemplates":[]}`)},
		"resources/read":           {model: devinReadModel, input: true, answer: devinUnknownResource},
		"resources/subscribe":      {model: devinURIModel},
		"resources/unsubscribe":    {model: devinURIModel},
		"logging/setLevel":         {model: devinSetLevelModel, answer: devinConstant(`{}`)},
		"completion/complete":      {model: devinCompletionModel},
		// The handshake transport reads server/discover's params as ping's
		// before it finds no such method there (w37/m1155/t005).
		"server/discover": {model: devinPingModel},
	}
)

// devinConstant is a handler that answers result whatever the params.
func devinConstant(result string) func(*pyValue) (json.RawMessage, *jsonrpc.Error) {
	return func(*pyValue) (json.RawMessage, *jsonrpc.Error) { return json.RawMessage(result), nil }
}

// devinUnknownPrompt is FastMCP's refusal of a prompt it does not have, the
// name as Python's repr writes it.
func devinUnknownPrompt(params *pyValue) (json.RawMessage, *jsonrpc.Error) {
	return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Unknown prompt: " + pythonRepr(params.byKey["name"].text)}
}

// devinUnknownResource is FastMCP's refusal of a resource it does not have,
// the uri as Python's repr writes it and as it is in data (SEP-2164).
func devinUnknownResource(params *pyValue) (json.RawMessage, *jsonrpc.Error) {
	uri := params.byKey["uri"].text
	data, _ := json.Marshal(struct {
		URI string `json:"uri"`
	}{uri})
	return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Resource not found: " + pythonRepr(uri), Data: data}
}

// serve answers a request for the method with params (nil when missing).
func (o devinOwnMethod) serve(method string, params *pyValue) (json.RawMessage, *jsonrpc.Error) {
	switch {
	case o.input && devinStatefulRequest(params):
		return nil, devinExpiredRequestState
	case params == nil && !o.model.nullable, params != nil && !o.model.holds(params):
		return nil, devinInvalidParams
	case o.answer == nil:
		return nil, devinMethodNotFound(method)
	}
	return o.answer(params)
}

// devinStatefulRequest reports params whose requestState is not null, which
// Devin's server refuses before it reads anything else (devinExpiredRequestState).
func devinStatefulRequest(params *pyValue) bool {
	state, ok := params.member("requestState")
	return ok && !state.null()
}

// devinMethodNotFound is Devin's refusal of a method its server does not
// serve, the method as data.
func devinMethodNotFound(method string) *jsonrpc.Error {
	data, _ := json.Marshal(method)
	return &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "Method not found", Data: data}
}

// devinServerCapabilities are what Devin's server advertises at initialize,
// whatever the protocol version and the client's capabilities.
var devinServerCapabilities = json.RawMessage(`{"logging":{},"prompts":{"listChanged":true},"resources":{"subscribe":false,"listChanged":true},"tools":{"listChanged":true}}`)

var (
	// devinInvalidParams is the refusal of params the request model does not
	// hold, in the Python SDK's words.
	devinInvalidParams = &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Invalid request parameters", Data: json.RawMessage(`""`)}
	// devinExpiredRequestState is the refusal of a requestState, which a
	// client echoes from a multi round-trip answer the server never gave.
	devinExpiredRequestState = &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "Invalid or expired requestState", Data: json.RawMessage(`{"reason":"invalid_request_state"}`)}
)

// devinMessage is a POST as Devin's transport read it.
type devinMessage struct {
	kind  devinMessageKind
	value *pyValue
	// message is its id and method, each under its exact name and the last of
	// two. bex reads the rest from value.
	message mcpMessage
}

// readDevinMessage reads body as Devin's transport does, and answers what it
// refuses: HTTP 400 application/json, id null, in its words and with no
// newline. It reports false when it has answered.
func readDevinMessage(w http.ResponseWriter, body []byte) (devinMessage, bool) {
	refuse := func(code int64, words string) (devinMessage, bool) {
		writeDevinRefusal(w, http.StatusBadRequest, code, words)
		return devinMessage{}, false
	}
	value, fault := parsePyJSON(body)
	if fault != nil {
		return refuse(jsonrpc.CodeParseError, "Parse error: "+fault.message(body))
	}
	kind, errs := devinUnion(value)
	if kind == devinUnread {
		return refuse(jsonrpc.CodeInvalidParams, devinValidationError(errs))
	}
	read := devinMessage{kind: kind, value: value, message: devinMCPMessage(value)}
	if kind != devinRequest {
		// A notification is no request whatever id it carries.
		read.message.ID = nil
	}
	return read, true
}

// devinMCPMessage is the id and method of the message value holds.
func devinMCPMessage(value *pyValue) mcpMessage {
	var message mcpMessage
	if id, ok := value.member("id"); ok {
		message.ID = id.raw
	}
	if method, ok := value.member("method"); ok && method.kind == pyStr {
		message.Method = method.text
	}
	return message
}

// readRequest reads the params of a request for a method bex serves as
// Devin's request model does, and returns the server's refusal when it
// refuses them. Otherwise it returns what the go-sdk is to read: a tools/call's
// name, and its arguments (devinStandIns) and _meta (devinHandshakeMeta) when
// they are not null; an initialize's
// protocol version, one bex speaks or else the latest, which Devin's server
// answers one it does not know with; and for ping and tools/list nothing,
// since neither answer reads its params, and Devin's server lists every
// tool whatever the cursor.
func (d devinMessage) readRequest() (mcpGoRead, *jsonrpc.Error) {
	params, _ := d.value.member("params")
	switch method := d.message.Method; method {
	case "tools/call":
		if devinStatefulRequest(params) {
			return mcpGoRead{}, devinExpiredRequestState
		}
		if params.null() || !devinCallModel.holds(params) {
			return mcpGoRead{}, devinInvalidParams
		}
		name := params.byKey["name"]
		read := []mcpGoMember{{"name", name.raw}}
		if arguments, _ := params.member("arguments"); !arguments.null() {
			read = append(read, mcpGoMember{"arguments", devinStandIns(arguments, mcpJSONInputs[name.text])})
		}
		meta, _ := params.member("_meta")
		if !meta.null() {
			read = append(read, mcpGoMember{"_meta", devinHandshakeMeta(meta)})
		}
		_, progress := meta.member("progressToken")
		return mcpGoRead{params: mcpObject(read), progress: progress}, nil
	case "initialize":
		if params.null() || !devinInitializeModel.holds(params) {
			return mcpGoRead{}, devinInvalidParams
		}
		version := mcpProtocolVersions[0]
		if v := params.byKey["protocolVersion"].text; slices.Contains(mcpProtocolVersions, v) {
			version = v
		}
		quoted, _ := json.Marshal(version)
		return mcpGoRead{params: mcpObject([]mcpGoMember{{"protocolVersion", quoted}})}, nil
	}
	schema := devinPingModel
	if d.message.Method == "tools/list" {
		schema = devinListModel
	}
	if params != nil && !schema.holds(params) {
		return mcpGoRead{}, devinInvalidParams
	}
	return mcpGoRead{params: json.RawMessage(`{}`)}, nil
}

// devinHandshakeMeta is a request's _meta as the go-sdk is to read it on the
// handshake transport, which reads no protocol version from it: without
// io.modelcontextprotocol/protocolVersion, which would have the go-sdk read
// the request in the 2026-07-28 protocol, and without a member that holds a
// number that is not finite, which Devin's server reads and keeps, and bex
// reads nothing from but the progress token, a string or an integer.
func devinHandshakeMeta(meta *pyValue) json.RawMessage {
	var members []mcpGoMember
	for _, key := range meta.keys {
		if member := meta.byKey[key]; key != mcpMetaProtocolVersion && !member.holdsNonFinite() {
			members = append(members, mcpGoMember{key, member.raw})
		}
	}
	if len(members) == len(meta.keys) {
		return meta.raw
	}
	return mcpObject(members)
}

// nonFinite reports a float jiter reads as NaN or as an infinity: NaN,
// Infinity and -Infinity, which JSON cannot hold, and a number past a
// float64's range, which the go-sdk cannot read.
func (v *pyValue) nonFinite() bool {
	return v.kind == pyFloat && (math.IsNaN(v.num) || math.IsInf(v.num, 0))
}

// holdsNonFinite reports a value that is, or holds, a nonFinite float.
func (v *pyValue) holdsNonFinite() bool {
	return v.nonFinite() || slices.ContainsFunc(v.items, (*pyValue).holdsNonFinite) ||
		slices.ContainsFunc(v.keys, func(key string) bool { return v.byKey[key].holdsNonFinite() })
}

// mcpJSONInputs are the inputs whose schema takes any JSON object, a JSON
// Schema each, by the names of the members that lead to them from the
// arguments: each that /mcp lists (TestMCPJSONInputsAreRefusedPastTheDepthBound),
// those of /mcp/cloud-agents among them (TestMCPDevinNonFiniteArguments).
var mcpJSONInputs = map[string][][]string{
	"create_agent_session":       {{"outputSchema"}},
	"send_agent_session_message": {{"outputSchema"}},
	"spawn_agent_session":        {{"outputSchema"}},
	"steer_agent_session":        {{"outputSchema"}},
	"create_agent_automation":    {{"template", "outputSchema"}},
	"update_agent_automation":    {{"template", "outputSchema"}},
}

// devinStandIns are a tools/call's arguments as the go-sdk is to read them.
// Devin's server reads NaN, Infinity and -Infinity, and a number past a
// float64's range as an infinity, and hands each to its tool, whose own
// validation refuses it where it takes no float (w37/092). bex's tools take
// none of them: each is written as mcputil.NonFiniteStandIn, which an input
// that takes no number refuses by its type, and each numeric input with its
// own validation, as it refuses a value that is not finite
// (TestCloudAgentsNumericInputsRefuseTheNonFiniteStandIn), so none reaches a
// store, a sandbox or a bill. Below one of jsonInputs, an input that takes any
// JSON, no number can stand in for one without changing what it means, so
// each keeps its bytes: the call is refused as before, NaN and the infinities
// as a body JSON cannot hold, and a number past a float64's range as a number
// the go-sdk cannot read.
func devinStandIns(v *pyValue, jsonInputs [][]string) json.RawMessage {
	if !v.holdsNonFinite() {
		return v.raw // every call but such a one, read with no copy
	}
	standIns, _ := v.withStandIns(jsonInputs)
	return standIns
}

// withStandIns is devinStandIns of v, in one pass, and whether it stood in
// for any number.
func (v *pyValue) withStandIns(jsonInputs [][]string) (json.RawMessage, bool) {
	switch v.kind {
	case pyFloat:
		if v.nonFinite() {
			return json.RawMessage(mcputil.NonFiniteStandIn), true
		}
	case pyList:
		items, changed := make([][]byte, len(v.items)), false
		for i, item := range v.items {
			var stood bool
			items[i], stood = item.withStandIns(nil)
			changed = changed || stood
		}
		if changed {
			return slices.Concat([]byte("["), bytes.Join(items, []byte(",")), []byte("]")), true
		}
	case pyDict:
		members, changed := make([]mcpGoMember, len(v.keys)), false
		for i, key := range v.keys {
			member, below, input := v.byKey[key], [][]string(nil), false
			for _, path := range jsonInputs {
				switch {
				case len(path) == 1 && path[0] == key:
					input = true
				case len(path) > 1 && path[0] == key:
					below = append(below, path[1:])
				}
			}
			value, stood := member.raw, false
			if !input || member.kind != pyDict { // the input itself refuses a number by its type
				value, stood = member.withStandIns(below)
			}
			members[i], changed = mcpGoMember{key, value}, changed || stood
		}
		if changed {
			return mcpObject(members), true
		}
	}
	return v.raw, false
}

// dispatch answers a message Devin's transport read as its server does: a
// notification with 202, whatever its method, since no notification bex
// serves changes what it answers; a request for one of devinOwnMethods as
// that server answers it with nothing to offer; a request for a method
// neither serves with -32601 "Method not found" and the method as data; and
// params the method's request model refuses with its refusal, before any tool
// is looked up. Each answer is written on Devin's event stream
// (writeDevinAnswer), and a refused initialize opens no session. Otherwise it
// reports how the go-sdk is to read the request, as Devin's server read it
// (readRequest), and that its answer is written on Devin's stream.
func (d *devinMessage) dispatch(w http.ResponseWriter) (mcpServed, bool) {
	if d.kind == devinNotification {
		answerDevinAccepted(w)
		return mcpServed{}, false
	}
	m := d.message
	id, _ := m.dispatchedID()
	if own, ok := devinOwnMethods[m.Method]; ok {
		params, _ := d.value.member("params")
		result, refusal := own.serve(m.Method, params)
		writeDevinAnswer(w, id, result, refusal)
		return mcpServed{}, false
	}
	if !slices.Contains(mcpRequestMethods, m.Method) {
		writeDevinAnswer(w, id, nil, devinMethodNotFound(m.Method))
		return mcpServed{}, false
	}
	read, refusal := d.readRequest()
	if refusal != nil {
		writeDevinAnswer(w, id, nil, refusal)
		return mcpServed{}, false
	}
	served := m.served(read)
	if !json.Valid(served.body) {
		// A NaN or an Infinity in an input that takes any JSON, which Devin's
		// server reads and no number can stand in for (devinStandIns).
		writeMCPGoError(w, http.StatusBadRequest, nil, jsonrpc.CodeParseError, "request body is not valid json", nil)
		return mcpServed{}, false
	}
	served.devin = true
	return served, true
}

// answerDevinAccepted acknowledges a message as Devin's transport does: 202,
// application/json, no body.
func answerDevinAccepted(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
}

// How Devin's MCP server writes its answer to a request (w37/087, read live
// on mcp.deepwiki.com on 2026-12-30): the Python SDK's transport answers
// every request, a refusal after the transport's included, on an event
// stream sse-starlette writes, and pydantic-core encodes each message.
//
//   - HTTP 200 text/event-stream with X-Accel-Buffering: no and
//     no-transform. bex keeps the API's no-store where Devin's stream reads
//     no-cache (TestMCPAnswersAreNoStore). Its body is chunked, with no
//     Content-Length (TestMCPDevinStreamIsChunked). Cloudflare, in front of
//     api.bex.co, takes X-Accel-Buffering off every answer (ADR018).
//   - Each message is an event, "event: message", its "data:" line and a
//     blank line, every line ended with "\r\n", sse-starlette's separator.
//   - A comment, ": ping - " and the time in UTC as Python's str writes it,
//     comes every 15 s while the request is answered.
//   - A string escapes only ", \ and the controls below U+0020, \b, \f, \n,
//     \r and \t by their letters and the rest as \u00xx in lowercase. Every
//     other character, <, >, & and U+2028 among them, is written as it is
//     (devinEncoded).

// devinPingEvery is how often sse-starlette sends its ping comment.
const devinPingEvery = 15 * time.Second

// devinPing is sse-starlette's ping comment at now.
func devinPing(now time.Time) []byte {
	layout := "2006-01-02 15:04:05.000000"
	if now.Nanosecond() < int(time.Microsecond) {
		layout = "2006-01-02 15:04:05" // as Python's str writes a whole second
	}
	return []byte(": ping - " + now.UTC().Format(layout) + "+00:00\r\n\r\n")
}

// devinEvent is message as an event of Devin's stream.
func devinEvent(message []byte) []byte {
	return slices.Concat([]byte("event: message\r\ndata: "), message, []byte("\r\n\r\n"))
}

// setDevinStreamHeader sets the headers Devin's stream is answered with.
func setDevinStreamHeader(h http.Header) {
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store, no-transform")
	h.Set("X-Accel-Buffering", "no")
	h.Set("Connection", "keep-alive")
}

// writeDevinAnswer answers a request with result, or with refusal when it is
// set, as Devin's server writes an answer: HTTP 200, one event, and id as it
// writes the request's back. The flush sends the event before the handler
// returns: net/http gives a short body still unsent then a Content-Length,
// which no answer on Devin's stream carries.
func writeDevinAnswer(w http.ResponseWriter, id any, result json.RawMessage, refusal *jsonrpc.Error) {
	setDevinStreamHeader(w.Header())
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(devinEvent(devinAnswerMessage(id, result, refusal)))
	_ = http.NewResponseController(w).Flush()
}

// devinAnswerMessage is a JSON-RPC answer in Devin's server's bytes, with no
// newline: its error when refusal is set, and otherwise its result.
func devinAnswerMessage(id any, result json.RawMessage, refusal *jsonrpc.Error) []byte {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      any             `json:"id"`
		Result  json.RawMessage `json:"result,omitempty"`
		Error   *jsonrpc.Error  `json:"error,omitempty"`
	}{"2.0", id, result, refusal})
	return devinEncoded(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}

// devinEncoded is the JSON b with each string written as pydantic-core
// writes it, where Go's encoders escape <, >, &, U+2028, U+2029 and, in a
// json.RawMessage, any character; its other bytes are b's.
func devinEncoded(b []byte) []byte {
	if !bytes.Contains(b, []byte(`\u`)) && !bytes.Contains(b, []byte(`\/`)) {
		return b // its other escapes are pydantic-core's, and JSON holds no control unescaped
	}
	out := make([]byte, 0, len(b))
	quoted := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '"':
			quoted = !quoted
		case c != '\\' || !quoted || i+1 == len(b):
		case b[i+1] == '/':
			out, i = append(out, '/'), i+1
			continue
		case b[i+1] == 'u':
			if r, size := devinEscapedRune(b[i:]); size > 0 {
				out, i = appendDevinRune(out, r), i+size-1
				continue
			}
		default:
			out, i = append(out, c, b[i+1]), i+1
			continue
		}
		out = append(out, c)
	}
	return out
}

// devinEscapedRune is the character the \u escape that begins s spells, a
// surrogate pair's two included, and how many bytes they take; 0 for a lone
// surrogate or a malformed escape, which stays as written.
func devinEscapedRune(s []byte) (rune, int) {
	hex := func(s []byte) (rune, bool) {
		n, err := strconv.ParseUint(string(s), 16, 16)
		return rune(n), err == nil && len(s) == 4
	}
	if len(s) < 6 {
		return 0, 0
	}
	r, ok := hex(s[2:6])
	switch {
	case !ok || 0xDC00 <= r && r <= 0xDFFF:
		return 0, 0
	case r < 0xD800 || r > 0xDBFF:
		return r, 6
	case len(s) >= 12 && s[6] == '\\' && s[7] == 'u':
		if low, ok := hex(s[8:12]); ok && 0xDC00 <= low && low <= 0xDFFF {
			return (r-0xD800)<<10 | (low - 0xDC00) + 0x10000, 12
		}
	}
	return 0, 0
}

// appendDevinRune writes r in a string as pydantic-core writes it.
func appendDevinRune(out []byte, r rune) []byte {
	if escaped, ok := devinEscapes[r]; ok {
		return append(out, escaped...)
	}
	if r < 0x20 {
		return fmt.Appendf(out, `\u%04x`, r)
	}
	return utf8.AppendRune(out, r)
}

var devinEscapes = map[rune]string{'"': `\"`, '\\': `\\`, '\b': `\b`, '\f': `\f`, '\n': `\n`, '\r': `\r`, '\t': `\t`}

// devinBytes is a message the go-sdk wrote for the request as Devin's server
// writes it: the request's id, the result as mcpGoResult has it, whose
// members Devin's server writes in the same order, an initialize result with
// Devin's capabilities, and its bytes.
func (s mcpServed) devinBytes(message []byte) []byte {
	message = s.mcpGoResult(s.withID(message))
	if s.method == "initialize" {
		message = withDevinCapabilities(message)
	}
	return devinEncoded(message)
}

// withDevinCapabilities is an initialize answer with the capabilities Devin's
// server advertises in place of the go-sdk's (w37/088).
func withDevinCapabilities(answer []byte) []byte {
	return editMCPResult(answer, func(result []mcpGoMember) []mcpGoMember {
		for i := range result {
			if result[i].key == "capabilities" {
				result[i].value = devinServerCapabilities
			}
		}
		return result
	})
}

// devinAnswerWriter writes the go-sdk's answer to a request on
// /mcp/cloud-agents on Devin's stream: each event the go-sdk writes, one
// message in one Write, as an event of Devin's, and a ping every
// devinPingEvery until the answer. The go-sdk writes from another goroutine
// than the request's, and the ping from a third, so writes take mu, and the
// go-sdk's headers go to a map of their own.
//
// The stream starts with the go-sdk's first event, or with the first ping
// when none came by then, where Devin's transport sends its headers at
// once: what the go-sdk refuses before it answers on its stream, it answers
// within the request's first milliseconds, and that is written as
// mcpGoAnswerWriter writes it.
//
// A request Devin's 2026-07-28 entry serves (served.modernID) is answered as
// that entry answers it instead (handle_modern_request): as JSON when the
// answer comes first, with the status its code maps to; on an event stream
// from the first notification, or from the first ping when 15 s pass
// before either, each event in json.dumps' bytes (devinModernBytes); and
// with a bare ": ping" comment after each 15 s with no event.
type devinAnswerWriter struct {
	next   http.ResponseWriter
	served mcpServed
	header http.Header // the go-sdk's

	mu     sync.Mutex
	status int                // the status the go-sdk gave before it wrote
	state  devinAnswerState   // guarded by mu
	pass   *mcpGoAnswerWriter // the go-sdk's answer that is no event stream

	stop, stopped chan struct{}
	quiet         chan struct{} // an event was written, which a modern answer's next ping waits for 15 s after
}

type devinAnswerState uint8

const (
	devinAnswerPending devinAnswerState = iota
	devinAnswerStreaming
	devinAnswerSent // the answer is written, the stream's last event, and no ping follows it
	devinAnswerPassed
)

// newDevinAnswerWriter starts the pings, every every, which finish stops.
func newDevinAnswerWriter(next http.ResponseWriter, served mcpServed, every time.Duration) *devinAnswerWriter {
	w := &devinAnswerWriter{
		next: next, served: served, header: http.Header{},
		stop: make(chan struct{}), stopped: make(chan struct{}), quiet: make(chan struct{}, 1),
	}
	go w.ping(every)
	return w
}

func (w *devinAnswerWriter) ping(every time.Duration) {
	defer close(w.stopped)
	timer := time.NewTimer(every)
	defer timer.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-w.quiet:
			timer.Reset(every)
		case now := <-timer.C:
			w.pingAt(now)
			timer.Reset(every)
		}
	}
}

// pingAt writes the ping of now, unless the go-sdk's answer was written: the
// handler returns, and finish stops the ticker, only some time after that.
func (w *devinAnswerWriter) pingAt(now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state == devinAnswerPending {
		w.startLocked()
	}
	if w.state != devinAnswerStreaming {
		return
	}
	ping := devinPing(now)
	if w.served.modern() {
		ping = []byte(devinModernPing)
	}
	_ = w.writeLocked(ping) // the go-sdk meets a client gone at its own next write
}

// startLocked sends Devin's stream's status and headers.
func (w *devinAnswerWriter) startLocked() {
	setDevinStreamHeader(w.next.Header())
	w.next.WriteHeader(http.StatusOK)
	w.state = devinAnswerStreaming
}

func (w *devinAnswerWriter) writeLocked(b []byte) error {
	if _, err := w.next.Write(b); err != nil {
		return err
	}
	return http.NewResponseController(w.next).Flush()
}

// Header is the go-sdk's own, which reaches the wire only with an answer
// that is no event stream.
func (w *devinAnswerWriter) Header() http.Header { return w.header }

func (w *devinAnswerWriter) WriteHeader(code int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state == devinAnswerPending && w.status == 0 {
		w.status = code
	}
}

func (w *devinAnswerWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(b)
	message, event := goSDKEvent(b)
	answer := event && bytes.HasPrefix(message, []byte(mcpAnswerHead))
	if w.state == devinAnswerPending {
		mediaType, _, _ := mime.ParseMediaType(w.header.Get("Content-Type"))
		switch {
		case mediaType != "text/event-stream" || w.status != 0 && w.status != http.StatusOK:
			w.passLocked()
		case w.served.modern() && answer:
			// Before a notification or a ping: as JSON.
			w.state = devinAnswerSent
			json, status := w.served.devinModernBytes(message)
			writeDevinModernJSON(w.next, status, json)
			return n, nil
		default:
			w.startLocked()
		}
	}
	if w.state == devinAnswerPassed {
		return w.pass.Write(b)
	}
	if event {
		if answer {
			w.state = devinAnswerSent
		}
		if w.served.modern() {
			message, _ = w.served.devinModernBytes(message)
			select {
			case w.quiet <- struct{}{}:
			default:
			}
		} else {
			message = w.served.devinBytes(message)
		}
		b = devinEvent(message)
	}
	if err := w.writeLocked(b); err != nil {
		return 0, err
	}
	return n, nil
}

// goSDKEvent is the message of the one event b holds as the go-sdk writes
// it, and whether b is one.
func goSDKEvent(b []byte) ([]byte, bool) {
	message, ok := bytes.CutPrefix(b, []byte("event: message\ndata: "))
	if ok {
		message, ok = bytes.CutSuffix(message, []byte("\n\n"))
	}
	return message, ok && !bytes.ContainsAny(message, "\r\n")
}

// passLocked writes the go-sdk's answer, which is no event stream, as
// mcpGoAnswerWriter writes it.
func (w *devinAnswerWriter) passLocked() {
	maps.Copy(w.next.Header(), w.header)
	w.pass = &mcpGoAnswerWriter{ResponseWriter: mcpCacheControlWriter{w.next}, served: w.served}
	if w.status != 0 {
		w.pass.WriteHeader(w.status)
	}
	w.state = devinAnswerPassed
}

// FlushError is the flush http.ResponseController, and so the SDK, uses:
// each event is flushed once written.
func (w *devinAnswerWriter) FlushError() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state != devinAnswerPassed {
		return nil
	}
	return http.NewResponseController(w.next).Flush()
}

// finish stops the pings, and sends the go-sdk's status when it wrote
// nothing. It runs before the request's handler returns, a panic's
// included, so nothing writes after it.
func (w *devinAnswerWriter) finish() {
	close(w.stop)
	<-w.stopped
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.state == devinAnswerPending && w.status != 0 {
		w.passLocked()
	}
}
