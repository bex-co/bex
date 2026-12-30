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
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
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
// ignores the rest.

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
// range as an infinity.
type jiter struct{ data []byte }

func parsePyJSON(body []byte) (*pyValue, *jiterError) {
	p := jiter{body}
	v, end, err := p.value(p.skip(0), 0)
	if err != nil {
		return nil, err
	}
	if end = p.skip(end); end < len(body) {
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
	if len(text) > pyIntMaxLength {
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
				out, j = utf8.AppendRune(out, r), end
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
	case depth > jiterDepthLimit:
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
		if i = p.skip(i + 1); len(v.keys) == 0 && depth > jiterDepthLimit {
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
)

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
		f, ok := pyLaxFloat(v)
		return ok && f >= s.lo && f <= s.hi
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

	devinCallModel = pyModelOf(
		pyReq("name", pyStrSchema),
		pyOpt("arguments", pyDictOrNone),
		pyOpt("_meta", pyRequestMeta),
		pyOpt("task", pyNullable(pyModelOf(pyOpt("ttl", pyNullable(pyIntSchema))))),
		pyOpt("inputResponses", pyNullable(pyDictOf(devinInputResponse))),
	)
)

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
	// message is its members under their exact names, the last of two, as bex
	// reads a message elsewhere.
	message mcpMessage
}

// readDevinMessage reads body as Devin's transport does, and answers what it
// refuses: HTTP 400 application/json, id null, in its words and with no
// newline. It reports false when it has answered.
func readDevinMessage(w http.ResponseWriter, body []byte) (devinMessage, bool) {
	refuse := func(code int64, words string) (devinMessage, bool) {
		var b bytes.Buffer
		encoder := json.NewEncoder(&b)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(struct {
			JSONRPC string        `json:"jsonrpc"`
			ID      any           `json:"id"`
			Error   jsonrpc.Error `json:"error"`
		}{"2.0", nil, jsonrpc.Error{Code: code, Message: words}})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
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
	read := devinMessage{kind: kind, value: value}
	raw := func(key string) json.RawMessage {
		if member, ok := value.member(key); ok {
			return member.raw
		}
		return nil
	}
	read.message = mcpMessage{JSONRPC: raw("jsonrpc"), ID: raw("id"), Params: raw("params"), Result: raw("result"), Error: raw("error")}
	if method, ok := value.member("method"); ok && method.kind == pyStr {
		read.message.Method = method.text
	}
	if kind != devinRequest {
		// A notification is no request whatever id it carries.
		read.message.ID = nil
	}
	return read, true
}

// readRequest reads the params of a request for a method bex serves as
// Devin's request model does, and returns the server's refusal when it
// refuses them. Otherwise it returns what the go-sdk is to read: a tools/call's
// name, and its arguments and _meta when they are not null; an initialize's
// protocol version, one bex speaks or else the latest, which Devin's server
// answers one it does not know with; and for ping and tools/list nothing,
// since neither answer reads its params, and Devin's server lists every
// tool whatever the cursor.
func (d devinMessage) readRequest() (mcpGoRead, *jsonrpc.Error) {
	params, _ := d.value.member("params")
	switch method := d.message.Method; method {
	case "tools/call":
		if state, ok := params.member("requestState"); ok && !state.null() {
			return mcpGoRead{}, devinExpiredRequestState
		}
		if params.null() || !devinCallModel.holds(params) {
			return mcpGoRead{}, devinInvalidParams
		}
		read := []mcpGoMember{{"name", params.byKey["name"].raw}}
		for _, key := range []string{"arguments", "_meta"} {
			if member, _ := params.member(key); !member.null() {
				read = append(read, mcpGoMember{key, member.raw})
			}
		}
		meta, _ := params.member("_meta")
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

// dispatch answers a message Devin's transport read as its server does: a
// notification with 202, whatever its method, since no notification bex
// serves changes what it answers; a request for a method bex does not serve
// with -32601 "Method not found" and the method as data; and params the
// method's request model refuses with its refusal, before any tool is looked
// up. Each refusal is written as mcp-go writes an error, HTTP 200 with the
// id as mcp-go writes it back, and a refused initialize opens no session.
// Otherwise it reports how the go-sdk is to read the request: as Devin's
// server read it (readRequest).
func (d *devinMessage) dispatch(w http.ResponseWriter) (mcpServed, bool) {
	if d.kind == devinNotification {
		answerDevinAccepted(w)
		return mcpServed{}, false
	}
	m := d.message
	id, _ := m.dispatchedID()
	if !slices.Contains(mcpRequestMethods, m.Method) {
		method, _ := json.Marshal(m.Method)
		writeMCPGoError(w, http.StatusOK, id, jsonrpc.CodeMethodNotFound, "Method not found", method)
		return mcpServed{}, false
	}
	read, refusal := d.readRequest()
	if refusal != nil {
		writeMCPGoError(w, http.StatusOK, id, refusal.Code, refusal.Message, refusal.Data)
		return mcpServed{}, false
	}
	served := m.served(read)
	if !json.Valid(served.body) {
		// A NaN or an Infinity Devin's server reads, which the go-sdk cannot.
		writeMCPGoError(w, http.StatusBadRequest, nil, jsonrpc.CodeParseError, "request body is not valid json", nil)
		return mcpServed{}, false
	}
	return served, true
}

// answerDevinAccepted acknowledges a message as Devin's transport does: 202,
// application/json, no body.
func answerDevinAccepted(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
}
