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

// query_values.go is the one conversion policy between pgx's decoded cells and
// the JSON every query surface emits (w4/m157, w36/m841). collectQueryRows
// applies it to each row before the encoded-size budget, so REST and MCP
// encode, and GraphQL stringifies, the same values. pgx's default decoding is
// truthful for most types but not for these, each traced in the pinned v5.11.0
// codecs:
//
//   - float4/float8 NaN and ±Infinity decode to Go floats encoding/json refuses,
//     failing the whole query → the tokens "NaN", "Infinity", "-Infinity".
//   - numeric ±Infinity decode to a pgtype.Numeric whose MarshalJSON writes 0,
//     and numeric NaN to a quoted "NaN" → the same three tokens as strings.
//   - date/timestamp/timestamptz ±infinity decode to pgtype.InfinityModifier, an
//     int8 that encodes as 1/-1 → PostgreSQL's own "infinity"/"-infinity".
//   - uuid decodes to a [16]byte that encodes as a number array → the canonical
//     lowercase hyphenated string.
//   - an array decodes to one flat []any, dropping its dimensions → re-decoded
//     through pgtype.Array[any], which keeps them, and nested to match to_json.
//   - json/jsonb unmarshal into any, rounding every number through float64 and
//     turning a JSON null or string into a Go nil or bare string → the
//     server's JSON text, kept by query-local codecs (registerQueryCodecs).
//   - xml/_xml decode to []byte, indistinguishable from bytea → plain UTF-8
//     strings kept by query-local codecs (registerQueryCodecs), leaving bytea
//     untouched as base64 []byte.
//   - "char" (pg_class.relkind and the other catalog kinds) decodes to a rune,
//     which encodes as its number → PostgreSQL's text for the byte, kept by a
//     query-local codec (queryCharCodec).
//   - macaddr/macaddr8 decode to net.HardwareAddr ([]byte) and would base64-
//     encode → canonical colon-hex strings (with _macaddr8 registered so
//     macaddr8[] decodes as an array too).
//   - inet/cidr decode to netip.Prefix → canonical CIDR strings so GraphQL
//     cells do not carry extra JSON quotes while REST/MCP stay identical.
//   - a finite date/timestamp/timestamptz outside years 0–9999 decodes to a
//     time.Time encoding/json refuses, failing the whole query → an ISO 8601
//     expanded-year string (expandedYearTime).
//   - ranges (pgtype.Range[any]) and multiranges
//     (pgtype.Multirange[pgtype.Range[any]]) carry bounds that bypass scalar
//     normalization → bounds are normalized recursively.
//   - geometric types (point, box, circle, line, lseg, path, polygon) lack
//     MarshalJSON (except point) and crash encoding/json on NaN/±Infinity
//     coordinates → canonical PostgreSQL geometric text strings.
//   - time, interval, bit/varbit, tsvector, and tid lack MarshalJSON and would
//     leak raw Go pgtype structs → canonical PostgreSQL text strings.
//
// Everything else — finite numbers (including exact Numeric digits), integers,
// text, bytea, year 0–9999 times, NULL — keeps pgx's value and its existing
// encoding.
package postgres

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math"
	"net"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// macaddr8ArrayOID is PostgreSQL's built-in _macaddr8 catalog OID (adjacent to
// pgtype.Macaddr8OID = 774; omitted from pgx's defaultMap).
const macaddr8ArrayOID uint32 = 775

// registerQueryCodecs installs all query-local codecs on the one-statement
// connection's type map.
func registerQueryCodecs(m *pgtype.Map) {
	registerQueryJSONCodecs(m)
	registerQueryXMLCodecs(m)
	m.RegisterType(&pgtype.Type{Name: "char", OID: pgtype.QCharOID, Codec: queryCharCodec{}})
	if mac8, ok := m.TypeForOID(pgtype.Macaddr8OID); ok {
		m.RegisterType(&pgtype.Type{Name: "_macaddr8", OID: macaddr8ArrayOID, Codec: &pgtype.ArrayCodec{ElementType: mac8}})
	}
}

// registerQueryJSONCodecs swaps the query connection's json and jsonb codecs
// for ones that decode a value bound for any as its own JSON text. The array
// types are registered again too: an ArrayCodec scans elements through the
// ElementType it was built with, not through the map, so json[] and jsonb[]
// would otherwise keep rounding. The connection serves one statement, so no
// other reader sees the change.
func registerQueryJSONCodecs(m *pgtype.Map) {
	jsonType := &pgtype.Type{Name: "json", OID: pgtype.JSONOID,
		Codec: &pgtype.JSONCodec{Marshal: json.Marshal, Unmarshal: unmarshalQueryJSON}}
	jsonbType := &pgtype.Type{Name: "jsonb", OID: pgtype.JSONBOID,
		Codec: &pgtype.JSONBCodec{Marshal: json.Marshal, Unmarshal: unmarshalQueryJSON}}
	m.RegisterType(jsonType)
	m.RegisterType(jsonbType)
	m.RegisterType(&pgtype.Type{Name: "_json", OID: pgtype.JSONArrayOID, Codec: &pgtype.ArrayCodec{ElementType: jsonType}})
	m.RegisterType(&pgtype.Type{Name: "_jsonb", OID: pgtype.JSONBArrayOID, Codec: &pgtype.ArrayCodec{ElementType: jsonbType}})
}

// registerQueryXMLCodecs swaps xml and _xml so values bound for any decode to
// copied UTF-8 strings rather than []byte (which encoding/json and GraphQL
// base64-encode like bytea). bytea is untouched.
func registerQueryXMLCodecs(m *pgtype.Map) {
	xmlType := &pgtype.Type{Name: "xml", OID: pgtype.XMLOID,
		Codec: &pgtype.XMLCodec{Marshal: xml.Marshal, Unmarshal: unmarshalQueryXML}}
	m.RegisterType(xmlType)
	m.RegisterType(&pgtype.Type{Name: "_xml", OID: pgtype.XMLArrayOID, Codec: &pgtype.ArrayCodec{ElementType: xmlType}})
}

// queryCharCodec decodes "char", PostgreSQL's one-byte type, to the server's own
// text. It is a codec and not a normalizeQueryValue case because pgx's rune is
// an int32, the Go type of an int4 too. Arrays and records find it through the
// map: QCharCodec plans no scan into an any, so pgx looks the element type up.
type queryCharCodec struct{ pgtype.QCharCodec }

// DecodeValue spells the binary format's byte as PostgreSQL's charout does: a
// zero byte is empty, and one past ASCII a backslash and three octal digits. The
// text format already carries that spelling.
func (queryCharCodec) DecodeValue(_ *pgtype.Map, _ uint32, _ int16, src []byte) (any, error) {
	switch {
	case src == nil:
		return nil, nil
	case len(src) == 1 && src[0] == 0:
		return "", nil
	case len(src) == 1 && src[0] >= utf8.RuneSelf:
		return fmt.Sprintf(`\%03o`, src[0]), nil
	}
	return string(src), nil
}

// unmarshalQueryJSON keeps JSON text bound for an any (a cell or an array
// element) as a json.RawMessage, so its numbers keep every digit and a JSON
// null or string stays JSON rather than becoming SQL NULL or bare text. The
// bytes are copied because pgx reuses the row buffer they point into.
func unmarshalQueryJSON(data []byte, v any) error {
	if p, ok := v.(*any); ok {
		*p = json.RawMessage(bytes.Clone(data))
		return nil
	}
	return json.Unmarshal(data, v)
}

// unmarshalQueryXML copies XML bytes bound for an any into an immutable Go
// string so it never aliases pgx's row buffer and never base64-encodes.
func unmarshalQueryXML(data []byte, v any) error {
	if p, ok := v.(*any); ok {
		*p = string(data)
		return nil
	}
	return xml.Unmarshal(data, v)
}

// queryArrayColumns marks the result columns whose registered codec is pgx's
// ArrayCodec, decided by the field's type OID through the connection's own type
// map rather than by Go slice kind (bytea is a []byte, not an SQL array). An
// unregistered OID keeps pgx's default string/bytes decoding.
func queryArrayColumns(m *pgtype.Map, fields []pgconn.FieldDescription) []bool {
	arrays := make([]bool, len(fields))
	for i, f := range fields {
		if typ, ok := m.TypeForOID(f.DataTypeOID); ok {
			_, arrays[i] = typ.Codec.(*pgtype.ArrayCodec)
		}
	}
	return arrays
}

// decodeQueryArray decodes one non-NULL array cell keeping its dimensions:
// pgtype.Array[any] records them where the default []any target discards them.
// The raw cell was already bounded by collectQueryRows' byte budgets.
func decodeQueryArray(m *pgtype.Map, f pgconn.FieldDescription, raw []byte) (any, error) {
	var arr pgtype.Array[any]
	if err := m.Scan(f.DataTypeOID, f.Format, raw, &arr); err != nil {
		return nil, errQueryFailed
	}
	if !arr.Valid {
		return nil, nil
	}
	return nestQueryArray(arr.Elements, arr.Dims)
}

// nestQueryArray reshapes an array's row-major elements into nested slices,
// one level per dimension: a 2×2 int[] becomes [[1,2],[3,4]], one dimension
// stays a flat list and a zero-dimension (empty) array becomes []. JSON indexes
// are ordinal, so a custom lower bound is not represented — only the lengths
// and element order are. Every length must be positive and their product must
// equal the element count; checking that before nesting bounds the allocation
// by the elements already decoded.
func nestQueryArray(elems []any, dims []pgtype.ArrayDimension) (any, error) {
	if len(dims) == 0 {
		if len(elems) != 0 {
			return nil, errQueryFailed
		}
		return []any{}, nil
	}
	cardinality := 1
	for _, d := range dims {
		if d.Length <= 0 || int(d.Length) > len(elems) {
			return nil, errQueryFailed
		}
		cardinality *= int(d.Length)
		if cardinality > len(elems) {
			return nil, errQueryFailed
		}
	}
	if cardinality != len(elems) {
		return nil, errQueryFailed
	}
	return nestDims(elems, dims), nil
}

func nestDims(elems []any, dims []pgtype.ArrayDimension) []any {
	if len(dims) == 1 {
		return elems
	}
	n := int(dims[0].Length)
	stride := len(elems) / n
	out := make([]any, n)
	for i := range out {
		out[i] = nestDims(elems[i*stride:(i+1)*stride:(i+1)*stride], dims[1:])
	}
	return out
}

// normalizeQueryValue applies the policy above to one decoded value, recursing
// through (possibly nested) arrays, ranges, and multiranges in place. A
// temporal or numeric infinity marker outside the states the codecs define is
// refused rather than guessed.
func normalizeQueryValue(v any) (any, error) {
	switch v := v.(type) {
	case float64:
		if token, special := floatToken(v); special {
			return token, nil
		}
	case float32:
		if token, special := floatToken(float64(v)); special {
			return token, nil
		}
	case pgtype.Numeric:
		switch {
		case !v.Valid || v.InfinityModifier == pgtype.Finite && !v.NaN:
			return v, nil // exact digits via Numeric.MarshalJSON, or null
		case v.NaN:
			return "NaN", nil
		case v.InfinityModifier == pgtype.Infinity:
			return "Infinity", nil
		case v.InfinityModifier == pgtype.NegativeInfinity:
			return "-Infinity", nil
		}
		return nil, errQueryFailed
	case pgtype.InfinityModifier:
		switch v {
		case pgtype.Infinity:
			return "infinity", nil
		case pgtype.NegativeInfinity:
			return "-infinity", nil
		}
		return nil, errQueryFailed
	case [16]byte:
		return pgtype.UUID{Bytes: v, Valid: true}.String(), nil
	case net.HardwareAddr:
		if v == nil {
			return nil, nil
		}
		return v.String(), nil
	case netip.Prefix:
		if !v.IsValid() {
			return nil, nil
		}
		return v.String(), nil
	case time.Time:
		if y := v.Year(); y < 0 || y > 9999 {
			return expandedYearTime(v), nil
		}
	case pgtype.Range[any]:
		if !v.Valid {
			return nil, nil
		}
		return normalizeRange(v)
	case pgtype.Multirange[pgtype.Range[any]]:
		if v == nil {
			return nil, nil
		}
		for i, r := range v {
			nr, err := normalizeRange(r)
			if err != nil {
				return nil, err
			}
			v[i] = nr
		}
		return v, nil
	case pgtype.Point, pgtype.Box, pgtype.Circle, pgtype.Line, pgtype.Lseg, pgtype.Path, pgtype.Polygon:
		return driverTextValue(v.(driver.Valuer), pgFloatInfReplacer.Replace)
	case pgtype.Time, pgtype.Interval:
		return driverTextValue(v.(driver.Valuer), trimFractionalZeros)
	case pgtype.Bits:
		if v.Valid && (v.Len < 0 || int(v.Len) > len(v.Bytes)*8) {
			return nil, errQueryFailed
		}
		return driverTextValue(v, nil)
	case pgtype.TSVector, pgtype.TID:
		return driverTextValue(v.(driver.Valuer), nil)
	case []any:
		for i, elem := range v {
			n, err := normalizeQueryValue(elem)
			if err != nil {
				return nil, err
			}
			v[i] = n
		}
		return v, nil
	}
	return v, nil
}

func normalizeRange(r pgtype.Range[any]) (pgtype.Range[any], error) {
	if !r.Valid {
		return r, nil
	}
	if r.LowerType == pgtype.Inclusive || r.LowerType == pgtype.Exclusive {
		n, err := normalizeQueryValue(r.Lower)
		if err != nil {
			return pgtype.Range[any]{}, err
		}
		r.Lower = n
	}
	if r.UpperType == pgtype.Inclusive || r.UpperType == pgtype.Exclusive {
		n, err := normalizeQueryValue(r.Upper)
		if err != nil {
			return pgtype.Range[any]{}, err
		}
		r.Upper = n
	}
	return r, nil
}

var pgFloatInfReplacer = strings.NewReplacer("+Inf", "Infinity", "-Inf", "-Infinity")

func driverTextValue(v driver.Valuer, transform func(string) string) (any, error) {
	val, err := v.Value()
	if err != nil {
		return nil, errQueryFailed
	}
	if transform != nil {
		if s, ok := val.(string); ok {
			return transform(s), nil
		}
	}
	return val, nil
}

func trimFractionalZeros(s string) string {
	head, frac, ok := strings.Cut(s, ".")
	if !ok {
		return s
	}
	frac = strings.TrimRight(frac, "0")
	if frac == "" {
		return head
	}
	return head + "." + frac
}

// expandedYearTime spells a finite time whose year RFC 3339 cannot carry
// with ISO 8601's expanded year: a sign and at least six astronomical-year
// digits, so PostgreSQL's 0002 BC is -000001. The rest is the RFC3339Nano form
// year 0–9999 times already encode as — same fraction, same offset.
func expandedYearTime(t time.Time) string {
	sign, year := '+', t.Year()
	if year < 0 {
		sign, year = '-', -year
	}
	return fmt.Sprintf("%c%06d%s", sign, year, t.Format("-01-02T15:04:05.999999999Z07:00"))
}

// floatToken spells a non-finite float the way PostgreSQL does; a finite one
// reports false and stays the native number it already was.
func floatToken(v float64) (string, bool) {
	switch {
	case math.IsNaN(v):
		return "NaN", true
	case math.IsInf(v, 1):
		return "Infinity", true
	case math.IsInf(v, -1):
		return "-Infinity", true
	}
	return "", false
}
