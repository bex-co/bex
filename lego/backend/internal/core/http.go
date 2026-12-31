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

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type strictJSONDecodingKey struct{}

// WithStrictJSONDecoding marks a request whose JSON body must reject unknown
// fields and trailing values. The REST mount marks every authenticated /v1
// request (api.withRESTJSONBody, w2/m1039), so a misspelled field is a 400
// rather than an empty value that wipes what was stored; the signed public
// hooks are mounted outside it and decode as their senders send.
func WithStrictJSONDecoding(ctx context.Context) context.Context {
	return context.WithValue(ctx, strictJSONDecodingKey{}, true)
}

// StrictJSONDecoding reports whether ctx carries WithStrictJSONDecoding.
func StrictJSONDecoding(ctx context.Context) bool {
	strict, _ := ctx.Value(strictJSONDecodingKey{}).(bool)
	return strict
}

var safeJSONField = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)

// IDCharacters are the characters Render's and bex's resource and instance
// ids are made of. A refusal in Render's words that repeats the value sent
// (an id, a status code, a quantile, a log label) repeats it only when it is
// made of these, since anything else may be a secret pasted into the wrong
// field (ADR006 § A refusal names the field, w22/m1214).
var IDCharacters = regexp.MustCompile(`^[0-9a-z-]{0,64}$`)

// RepeatedID is sep and id when id is made of IDCharacters, and "" otherwise:
// what a refusal in Render's words that repeats the value adds to its text.
func RepeatedID(sep, id string) string {
	if IDCharacters.MatchString(id) {
		return sep + id
	}
	return ""
}

// DecodeJSON preserves encoding/json's historical one-value behavior for
// ordinary requests. A request marked by WithStrictJSONDecoding additionally
// rejects unknown struct fields and any second JSON value.
func DecodeJSON(r *http.Request, dst any) error {
	return decodeJSON(r.Context(), r.Body, dst)
}

func decodeJSON(ctx context.Context, reader io.Reader, dst any) error {
	if !StrictJSONDecoding(ctx) {
		return json.NewDecoder(reader).Decode(dst)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return errors.New("invalid JSON request body")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(dst); err != nil {
		return SafeJSONDecodeError(err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain exactly one JSON value")
	}
	// A type with UnmarshalJSON controls its own nested decode, so the outer
	// decoder's DisallowUnknownFields cannot see unknown keys inside it. Walk the
	// already-validated JSON shape against the Go destination as a second guard;
	// maps and RawMessage remain deliberately open, and known RawMessage fields
	// are decoded again by their owning handler.
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return errors.New("invalid JSON request body")
	}
	return rejectUnknownJSONFields(value, reflect.TypeOf(dst))
}

func rejectUnknownJSONFields(value any, target reflect.Type) error {
	for target != nil && target.Kind() == reflect.Pointer {
		target = target.Elem()
	}
	if target == nil {
		return nil
	}
	switch target.Kind() {
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		fields := jsonFieldTypes(target)
		for name, child := range object {
			fieldType, ok := fields.exact[name]
			if !ok {
				fieldType, ok = fields.lower[strings.ToLower(name)]
			}
			if !ok {
				if safeJSONField.MatchString(name) {
					return fmt.Errorf("request body contains unknown field %q", name)
				}
				return errors.New("request body contains an unknown field")
			}
			if err := rejectUnknownJSONFields(child, fieldType); err != nil {
				return err
			}
		}
	case reflect.Slice, reflect.Array:
		array, ok := value.([]any)
		if !ok {
			return nil
		}
		for _, child := range array {
			if err := rejectUnknownJSONFields(child, target.Elem()); err != nil {
				return err
			}
		}
	case reflect.Map:
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		for _, child := range object {
			if err := rejectUnknownJSONFields(child, target.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}

// jsonFields is one struct type's JSON field set, indexed both ways. lower
// mirrors exact by lowercased name because encoding/json matches object keys
// case-insensitively — the walk has to accept every key the decoder already
// accepted, and resolving that from a map beats rescanning the field list with
// EqualFold once per unmatched key on every request.
type jsonFields struct {
	exact map[string]reflect.Type
	lower map[string]reflect.Type
}

// jsonFieldCache memoizes jsonFieldTypes by reflect.Type. The strict-decode
// walk visits every struct node of every request body — including once per
// element of an array of structs — and the answer depends only on the Go type,
// so without this each request rebuilt the same maps. Bounded by the number of
// struct types in the binary.
var jsonFieldCache sync.Map // reflect.Type -> jsonFields

func jsonFieldTypes(target reflect.Type) jsonFields {
	if cached, ok := jsonFieldCache.Load(target); ok {
		return cached.(jsonFields)
	}
	fields := buildJSONFieldTypes(target)
	jsonFieldCache.Store(target, fields)
	return fields
}

// buildJSONFieldTypes is jsonFieldTypes' uncached body. Callers must treat the
// result as read-only — it is shared by every request for this type.
func buildJSONFieldTypes(target reflect.Type) jsonFields {
	fields := jsonFields{exact: map[string]reflect.Type{}, lower: map[string]reflect.Type{}}
	add := func(name string, fieldType reflect.Type) {
		fields.exact[name] = fieldType
		fields.lower[strings.ToLower(name)] = fieldType
	}
	for i := 0; i < target.NumField(); i++ {
		field := target.Field(i)
		if field.PkgPath != "" && !field.Anonymous {
			continue
		}
		tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if tag == "-" {
			continue
		}
		if tag == "" && field.Anonymous {
			embedded := field.Type
			for embedded.Kind() == reflect.Pointer {
				embedded = embedded.Elem()
			}
			if embedded.Kind() == reflect.Struct {
				for name, fieldType := range jsonFieldTypes(embedded).exact {
					add(name, fieldType)
				}
				continue
			}
		}
		if tag == "" {
			tag = field.Name
		}
		add(tag, field.Type)
	}
	return fields
}

// UnmarshalJSON applies the same context-selected strictness to nested raw JSON
// fragments decoded after the top-level request body. Failure errors are the
// safe, field-naming ones SafeJSONDecodeError produces in both modes, so a
// caller wrapping the error for the client never leaks encoding/json's raw
// Go-typed message (w4/369).
func UnmarshalJSON(ctx context.Context, data []byte, dst any) error {
	if !StrictJSONDecoding(ctx) {
		if err := json.Unmarshal(data, dst); err != nil {
			return SafeJSONDecodeError(err)
		}
		return nil
	}
	return decodeJSON(ctx, bytes.NewReader(data), dst)
}

// JSONFieldError is a decode error from a custom UnmarshalJSON whose message
// names only the field and the rule, so strict decoding may return it as
// written instead of the generic "invalid JSON request body" (w4/494).
type JSONFieldError struct{ Message string }

func (e *JSONFieldError) Error() string { return e.Message }

// SafeJSONDecodeError maps an encoding/json decode error to a client-safe
// message naming at most a safe JSON field, never echoing caller-supplied
// values, Go struct/type names, or raw *time.ParseError text.
func SafeJSONDecodeError(err error) error {
	if errors.Is(err, io.EOF) {
		return io.EOF
	}
	var fieldErr *JSONFieldError
	if errors.As(err, &fieldErr) {
		return errors.New(fieldErr.Message)
	}
	const unknownPrefix = "json: unknown field \""
	message := err.Error()
	if strings.HasPrefix(message, unknownPrefix) && strings.HasSuffix(message, "\"") {
		field := strings.TrimSuffix(strings.TrimPrefix(message, unknownPrefix), "\"")
		if safeJSONField.MatchString(field) {
			return fmt.Errorf("request body contains unknown field %q", field)
		}
		return errors.New("request body contains an unknown field")
	}
	var typeError *json.UnmarshalTypeError
	if errors.As(err, &typeError) {
		if safeJSONField.MatchString(typeError.Field) {
			return &JSONTypeError{message: fmt.Sprintf("request body contains an invalid value for field %q", typeError.Field)}
		}
		return &JSONTypeError{message: "invalid JSON request body"}
	}
	return errors.New("invalid JSON request body")
}

// JSONTypeError is SafeJSONDecodeError's refusal of a JSON value of the wrong
// type for its field, which Render's service create answers `invalid JSON`
// (resourcemeta.InvalidJSON, w6/m1169).
type JSONTypeError struct{ message string }

func (e *JSONTypeError) Error() string { return e.message }

// WriteJSON writes body as a JSON response with the given status.
//
// A nil slice is written as `[]`, never `null` — see emptyArray.
func WriteJSON(w http.ResponseWriter, status int, body any) {
	// Marshal before committing the status: a value encoding/json refuses (a
	// non-finite float) used to leave a 200 with an empty body (w4/480). Lists
	// are bounded by their routes' limits, so holding one in memory is cheap.
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(emptyArray(body)); err != nil {
		log.Printf("bex-api: encode response: %v", err)
		WriteErrStatus(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// emptyArray substitutes an empty slice for a nil one so an empty list
// response serializes as `[]` rather than encoding/json's `null`.
//
// Render's public API declares every list response as `type: array` with no
// `nullable` (internal/api/openapi/render-public-api-1.json: list-services,
// list-projects, listWorkflows, … all `{"type":"array"}`), so `null` is off
// contract on every empty list. A Go list handler reaches that state by
// accident: `var out []T` with nothing appended, a `store` read that returns
// nil, or core.Page slicing a nil input — none of which look wrong at the call
// site. Normalizing HERE, at the one serialization boundary every REST
// fragment shares, is what stops the next list route from reintroducing it;
// per-handler `make([]T, 0)` only fixes the routes someone remembered.
//
// Two deliberate exclusions, because for them `null` is the correct output and
// `[]`/`""` would be a regression: a type with its own MarshalJSON
// (json.RawMessage, which is a nil-able slice whose nil IS JSON null), and a
// byte slice (encoding/json renders those as a base64 STRING, so an empty one
// would answer `""`).
func emptyArray(body any) any {
	if body == nil {
		return body
	}
	v := reflect.ValueOf(body)
	if v.Kind() != reflect.Slice || !v.IsNil() {
		return body
	}
	t := v.Type()
	if t.Elem().Kind() == reflect.Uint8 || t.Implements(jsonMarshalerType) {
		return body
	}
	return reflect.MakeSlice(t, 0, 0).Interface()
}

var jsonMarshalerType = reflect.TypeFor[json.Marshaler]()

// RequestBudget bounds a request's work (w5/m286). It sits inside bex-api's
// 30 s HTTP write timeout (api.HTTPWriteTimeout, which a test holds it under),
// so a request past it is answered with REQUEST_TIMEOUT rather than cut into a
// CORS-less 502 while its work runs on. A GraphQL document (gqlExecTimeout)
// and an MCP call (MCPCallBudget) end sooner, inside it.
const RequestBudget = 28 * time.Second

// MCPCallBudget bounds an MCP call. It is shorter than RequestBudget because
// the go-sdk stops waiting for a call's answer the moment its HTTP request's
// context ends, so a call that lasted as long as its request was answered 200
// with an empty body (w34-routine/613). Over HTTP the call ends this much
// sooner than its request, however late in it the call started
// (api.mcpCallBudget); without one it starts with the tool. It is above
// wait_agent_sessions' 25 s wait, which answers timedOut itself.
const MCPCallBudget = RequestBudget - 2*time.Second

// RequestTimeoutCode is the error code of a request that ran out of
// RequestBudget or MCPCallBudget (or whose dependency call timed out).
const RequestTimeoutCode = "REQUEST_TIMEOUT"

// RequestTimedOutMessage says what a timed-out caller can rely on: the work
// was stopped, but a write may have committed first.
const RequestTimedOutMessage = "the request did not finish in time and was stopped; a change it was making may still have been applied, so check before retrying"

// timedOut is a deadline that is not already a developer-coded refusal. Its
// wrapped text can name internal hosts, so it is never shown.
func timedOut(err error) bool {
	var ce *CodedError
	return errors.Is(err, context.DeadlineExceeded) && !errors.As(err, &ce)
}

// WriteErr maps a domain error sentinel onto its HTTP status and writes the
// body. The envelope carries BOTH bex's original {"error": msg} shape (kept
// for existing tooling) and Render's public-API error schema
// (components.schemas.error: {"id", "message"}, verified against the
// render-oss/cli generated client) — a client written for Render (the
// official CLI, any Render SDK) reads `.message` to report a real failure
// reason instead of falling back to a generic "unknown error"; bex-only
// callers keep reading `.error` unchanged. One mapper for every feature's
// REST fragment, so the surfaces answer identically.
//
// A coded error adds `code`, unless a FilterErrorCodes wrapper on w refuses
// it, and `params` when it has any.
func WriteErr(w http.ResponseWriter, err error) {
	if timedOut(err) {
		log.Printf("bex-api: request timed out: %v", err)
		body := map[string]any{"error": RequestTimedOutMessage, "message": RequestTimedOutMessage, "id": statusErrID(http.StatusServiceUnavailable)}
		addErrorCode(w, body, RequestTimeoutCode)
		WriteJSON(w, http.StatusServiceUnavailable, body)
		return
	}
	if hungUp(w, err) {
		WriteHangUp(w)
		return
	}
	code := ErrorStatus(err)
	msg := restMessage(err)
	status, text, routeSentence := notFoundAnswer(w, err)
	if routeSentence {
		code, msg = status, text
	}
	var ce *CodedError
	if errors.As(err, &ce) {
		// A refusal that knows how long to wait says so (w4/528).
		if seconds, ok := ce.Params["retryAfterSeconds"].(int); ok && seconds > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
		}
		body := map[string]any{"error": msg, "message": msg, "id": statusErrID(code)}
		for k, v := range ce.Fields {
			body[k] = v
		}
		addErrorCode(w, body, ce.Code)
		// A route's own not-found sentence is the whole of Render's answer,
		// which carries no params.
		if ce.Params != nil && !routeSentence {
			body["params"] = ce.Params
		}
		WriteJSON(w, code, body)
		return
	}
	// An unclassified failure — no domain-error sentinel matched, so code is
	// still 500 — must not spill the raw error text: pgx and Kubernetes errors
	// carry constraint names, connection strings, and internal paths. Log the
	// real cause server-side (observability unchanged) and return a generic body.
	// Every classified (public) error keeps its intended, safe message. The
	// GraphQL surface shares IsPublicError so the two answer identically.
	if !IsPublicError(err) {
		log.Printf("bex-api: internal error: %v", err)
		WriteErrStatus(w, http.StatusInternalServerError, "internal error")
		return
	}
	// The plain path is exactly WriteErrStatus's envelope — delegate so the
	// {"error","message","id"} literal lives in one place and can't drift.
	WriteErrStatus(w, code, msg)
}

// codeFilterWriter carries FilterErrorCodes' keep to WriteErr. It forwards
// Flush, which the log tail and exec streams assert directly, and Unwrap, which
// http.ResponseController (a WebSocket upgrade's Hijack, a write deadline)
// walks.
type codeFilterWriter struct {
	http.ResponseWriter
	keep func(code string) bool
}

// FilterErrorCodes wraps w so WriteErr writes an error's code only when keep
// accepts it (w8/411). bex-api wraps every REST request: on one of Render's
// operations keep accepts only the pinned spec's errorCode vocabulary, as
// Render's error body carries no other code and the pinned CLI prints any code
// it gets. keep runs at most once per error written, never on a success.
func FilterErrorCodes(w http.ResponseWriter, keep func(code string) bool) http.ResponseWriter {
	return &codeFilterWriter{ResponseWriter: w, keep: keep}
}

func (w *codeFilterWriter) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (w *codeFilterWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// notFoundWriter carries AnswerNotFound's answer to WriteErr, forwarding
// Flush and Unwrap as codeFilterWriter does.
type notFoundWriter struct {
	http.ResponseWriter
	answer func(resource string) (status int, msg string, ok bool)
}

// AnswerNotFound wraps w so WriteErr answers a not-found of a kind of resource
// (NotFoundResource) with answer's status and text, and no params, when answer
// has one for that kind, and as it would without the wrapper otherwise.
// bex-api wraps every REST request, so a route answers Render's own sentence
// for a resource it cannot find (w6/390). answer runs at most once per error
// written, never on a success.
func AnswerNotFound(w http.ResponseWriter, answer func(resource string) (status int, msg string, ok bool)) http.ResponseWriter {
	return &notFoundWriter{ResponseWriter: w, answer: answer}
}

func (w *notFoundWriter) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (w *notFoundWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// notFoundAnswer is the answer of an AnswerNotFound wrapper anywhere in w's
// Unwrap chain to err, when err is a not-found of a kind of resource.
func notFoundAnswer(w http.ResponseWriter, err error) (int, string, bool) {
	resource := NotFoundResource(err)
	if resource == "" {
		return 0, "", false
	}
	if a, ok := wrapperIn[*notFoundWriter](w); ok {
		return a.answer(resource)
	}
	return 0, "", false
}

// StatusClientClosedRequest is what a request whose caller hung up before the
// answer gets (WriteHangUp): nginx's 499, which Traefik, bex's edge, records
// for the same request. Nobody reads it.
const StatusClientClosedRequest = 499

// WriteHangUp answers a request that ended because its caller hung up
// (CallerCanceled). That is no failure of bex-api's (w37/078): it is not
// logged, and the 499 keeps it out of the 5xx bex_api_http_requests_total
// counts for a failure, as GraphQL's canceled outcome does (w37/055).
func WriteHangUp(w http.ResponseWriter) {
	WriteErrStatus(w, StatusClientClosedRequest, "client closed request")
}

// hangUpWriter carries the context of the request it answers to WriteErr,
// forwarding Flush and Unwrap as codeFilterWriter does.
type hangUpWriter struct {
	http.ResponseWriter
	ctx context.Context
}

// AnswerHangUps lets WriteErr tell a request's caller hanging up from a
// failure: an error that is the request's own cancellation (CallerCanceled) is
// answered StatusClientClosedRequest and not logged. Any other error, a
// context.Canceled while the caller still waits included, is answered and
// logged as before. bex-api wraps every REST request (w37/078).
func AnswerHangUps(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&hangUpWriter{ResponseWriter: w, ctx: r.Context()}, r)
	})
}

func (w *hangUpWriter) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (w *hangUpWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// hungUp reports whether err is the cancellation of the request an
// AnswerHangUps wrapper anywhere in w's Unwrap chain answers.
func hungUp(w http.ResponseWriter, err error) bool {
	h, ok := wrapperIn[*hangUpWriter](w)
	return ok && CallerCanceled(h.ctx, err)
}

// wrapperIn is the first W in w's Unwrap chain, w included.
func wrapperIn[W http.ResponseWriter](w http.ResponseWriter) (W, bool) {
	for w != nil {
		if found, ok := w.(W); ok {
			return found, true
		}
		inner, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		w = inner.Unwrap()
	}
	var none W
	return none, false
}

// addErrorCode sets body's code unless a FilterErrorCodes wrapper anywhere in
// w's Unwrap chain refuses it.
func addErrorCode(w http.ResponseWriter, body map[string]any, code string) {
	if f, ok := wrapperIn[*codeFilterWriter](w); ok && !f.keep(code) {
		return
	}
	body["code"] = code
}

// IsPublicError reports whether err's message is safe to return to a client:
// it carries a domain-error sentinel (the cases WriteErr maps to a 4xx/503) or
// is a developer-authored CodedError. An error that is neither is an
// unclassified internal failure (a raw pgx/Kubernetes error) whose text must be
// replaced with a generic message. WriteErr (REST) and the GraphQL error
// sanitizer share this so both surfaces redact the same set — one source of
// truth for the redaction boundary.
func IsPublicError(err error) bool {
	var ce *CodedError
	if errors.As(err, &ce) {
		return true
	}
	switch {
	case errors.Is(err, ErrNotFound),
		errors.Is(err, ErrUnavailable),
		errors.Is(err, ErrBadRequest),
		errors.Is(err, ErrForbidden),
		errors.Is(err, ErrConflict),
		errors.Is(err, ErrBillingEnforced),
		errors.Is(err, ErrPaymentRequired),
		errors.Is(err, ErrGone),
		errors.Is(err, ErrTooLarge),
		errors.Is(err, ErrTooManyRequests):
		return true
	}
	return false
}

// WriteErrStatus writes an error response with an explicit status and message
// in WriteErr's exact envelope ({"id","error","message"}, Content-Type
// application/json). Use it for a failure that no domain-error sentinel carries
// — the auth gate's 401/503, a handler's parameter-validation 400, a
// method-not-allowed 405 — so every non-2xx path speaks the one Render-shaped
// error dialect a Render client (the official CLI, any SDK) keys on (w9/m38).
func WriteErrStatus(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]any{"error": msg, "message": msg, "id": statusErrID(status)})
}

// HandleJSON adapts the dominant REST handler shape — call the service, then
// write the mapped error or the JSON result — so each route registers only its
// call.
func HandleJSON(status int, fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(r)
		if err != nil {
			WriteErr(w, err)
			return
		}
		WriteJSON(w, status, v)
	}
}

// HandleNoBody is HandleJSON's shape for the verbs that answer an empty body
// (delete's 204, the async verbs' 202).
func HandleNoBody(status int, fn func(*http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(r); err != nil {
			WriteErr(w, err)
			return
		}
		w.WriteHeader(status)
	}
}

// HandleByID adapts the dominant read shape — call the service with the path
// id, then write the mapped error or the 200 JSON result.
func HandleByID[T any](fn func(context.Context, string) (T, error)) http.HandlerFunc {
	return HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return fn(r.Context(), r.PathValue("id"))
	})
}

// HandleMapped adapts the other dominant handler shape — call the service,
// then write the mapped error or the view-projected JSON result — so a route
// whose service result needs a render projection registers only its call and
// the projection.
func HandleMapped[T, V any](status int, fn func(*http.Request) (T, error), view func(T) V) http.HandlerFunc {
	return HandleJSON(status, func(r *http.Request) (any, error) {
		v, err := fn(r)
		if err != nil {
			return nil, err
		}
		return view(v), nil
	})
}

// WriteBadRequestBody answers a body that did not decode with the 400 that
// names why (an unknown field, malformed JSON), so a caller can tell a typo
// from a missing value.
func WriteBadRequestBody(w http.ResponseWriter, err error) {
	WriteErr(w, fmt.Errorf("%w: %s", ErrBadRequest, err))
}

// DecodeBody decodes the JSON request body into T. Decode failures wrap
// ErrBadRequest and keep a safe, field-naming detail when one is available —
// a bare "bad request" alone is unreachable for body validation (w4/m104).
func DecodeBody[T any](r *http.Request) (T, error) {
	var v T
	if err := DecodeJSON(r, &v); err != nil {
		var zero T
		return zero, fmt.Errorf("%w: %s", ErrBadRequest, err.Error())
	}
	return v, nil
}

// The bodies of the "replace the whole membership list" routes that projects
// and environments both expose (PUT …/{id}/service-links, /database-links,
// /keyvalue-links, /env-group-links). They are named structs rather than a
// map[string][]string because these routes are in the pinned Render contract
// and therefore strict-decoded: a map would silently accept a misspelled key
// that today answers 400, and would lose encoding/json's case-insensitive
// field matching.
type (
	ServiceLinks struct {
		ServiceIDs []string `json:"serviceIds"`
	}
	DatabaseLinks struct {
		DatabaseIDs []string `json:"databaseIds"`
	}
	KeyValueLinks struct {
		KeyValueIDs []string `json:"keyValueIds"`
	}
	EnvGroupLinks struct {
		EnvGroupIDs []string `json:"envGroupIds"`
	}
)

func (b ServiceLinks) IDs() []string  { return b.ServiceIDs }
func (b DatabaseLinks) IDs() []string { return b.DatabaseIDs }
func (b KeyValueLinks) IDs() []string { return b.KeyValueIDs }
func (b EnvGroupLinks) IDs() []string { return b.EnvGroupIDs }

// HandleLinks adapts the full-replace link routes: decode B, normalize an
// absent list to empty (a missing key clears the membership, it is not a
// no-op), call the setter with the path id, and write the projected 200. Use
// this when the projection is context-free and cannot fail (environments'
// toRenderEnvironment); use HandleLinksMapped when it needs the request context
// or can error.
func HandleLinks[B interface{ IDs() []string }, T, V any](set func(context.Context, string, []string) (T, error), view func(T) V) http.HandlerFunc {
	return HandleLinksMapped[B](set, func(_ context.Context, v T) (V, error) { return view(v), nil })
}

// HandleLinksMapped is HandleLinks for a setter whose render projection needs
// the request context and can fail — projects' renderProject reads a project's
// environment membership to populate Render's required environmentIds, a
// ctx+error shape the context-free view hook above cannot express (w6/m126).
// Wiring the projection into the helper itself is what makes it structurally
// impossible for a link write path to regress to emitting the internal view,
// the way the two-arg HandleLinks does for environments. Same decode +
// absent-list-clears semantics.
func HandleLinksMapped[B interface{ IDs() []string }, T, V any](set func(context.Context, string, []string) (T, error), view func(context.Context, T) (V, error)) http.HandlerFunc {
	return HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		body, err := DecodeBody[B](r)
		if err != nil {
			return nil, err
		}
		ids := body.IDs()
		if ids == nil {
			ids = []string{}
		}
		v, err := set(r.Context(), r.PathValue("id"), ids)
		if err != nil {
			return nil, err
		}
		return view(r.Context(), v)
	})
}

// DryRunRequested folds the two spellings of a dry-run request — the decoded
// body flag and the ?dryRun=true query parameter (w2/m29) — into one answer.
func DryRunRequested(r *http.Request, body bool) bool {
	return body || r.URL.Query().Get("dryRun") == "true"
}

// statusErrID maps an HTTP status onto the stable error id WriteErr/
// WriteErrStatus report in the "id" field, so both writers of the one dialect
// label a status identically.
func statusErrID(code int) string {
	switch code {
	case http.StatusBadRequest:
		return "bad_request"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusMethodNotAllowed:
		return "method_not_allowed"
	case http.StatusConflict:
		return "conflict"
	case http.StatusPaymentRequired:
		return "payment_required"
	case http.StatusGone:
		return "gone"
	case http.StatusRequestEntityTooLarge:
		return "payload_too_large"
	case http.StatusTooManyRequests:
		return "too_many_requests"
	case http.StatusServiceUnavailable:
		return "unavailable"
	case http.StatusNotImplemented:
		return "not_implemented"
	case StatusClientClosedRequest:
		return "client_closed_request"
	default:
		return "internal_error"
	}
}

const (
	// PositiveTTL is how long a positive authz or lookup answer may be reused.
	// A bearer token's introspection has its own, shorter window
	// (api.introspectionTTL, docs/ADR012-auth.md §8d).
	PositiveTTL = 30 * time.Second
	// CacheMax bounds a TTLCache; the expired are swept before a wholesale reset.
	CacheMax = 4096
)

// OryTransport is the one connection pool shared by every Ory/FGA-bound client
// (introspection, whoami, key management, authz checks): the traffic all targets
// one or two hosts, where the default transport's 2 idle conns would re-dial.
var OryTransport = func() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = 32
	// Close idle conns well before a middlebox or server idle timeout can drop
	// them under us: a request on a dropped conn fails with a reset (w4/695).
	tr.IdleConnTimeout = 30 * time.Second
	return tr
}()

// DrainClose drains and closes a response body so its connection returns to the
// pool for reuse.
func DrainClose(resp *http.Response) {
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}

const (
	// UpstreamTimeout bounds one operator-configured upstream observability read
	// (Loki, Prometheus, egress rollups) end to end. The API server's own
	// WriteTimeout does not create an upstream request deadline, so without this
	// a slow or wedged shared backend holds handler goroutines and sockets
	// indefinitely (codex round-8 #10). Generous by design: log/metrics range
	// queries legitimately take seconds; 30s is beyond every healthy response.
	UpstreamTimeout = 30 * time.Second
	// MaxUpstreamResponseBytes bounds one upstream JSON response before decode.
	// A query SHAPE is capped at the API layer, but the backend's actual byte
	// output is tenant-data-dependent; a compromised or misbehaving backend must
	// not be able to allocate unbounded API memory through the decode path. 64
	// MiB is comfortably above a maximal 5000-entry Loki range response.
	MaxUpstreamResponseBytes = 64 << 20
)

// RequestDurationBuckets are bex-api's request-duration histogram buckets
// (seconds): dense where a REST/GraphQL call should live (5ms–1s), thinning to
// the 30s GraphQL execution bound so a pathological document still lands in a
// real bucket rather than +Inf. 15, 20 and 25 s split the tail where the logs
// scan budget (18 s) and the REST RequestBudget (28 s) cut a request, so its
// quantiles there are counted rather than interpolated across 10–30 s
// (w5/m503).
var RequestDurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 15, 20, 25, 30}

// ErrUpstreamResponseTooLarge reports a bounded upstream decode that exceeded
// MaxUpstreamResponseBytes — rejected before the large allocation, never a
// silent truncation.
var ErrUpstreamResponseTooLarge = errors.New("upstream response exceeds size limit")

// UpstreamClient is the bounded default for the observability sources (Loki,
// Prometheus, egress queries) when one is not injected: total request timeout
// over the shared pooled transport. These are buffered JSON reads, not streams,
// so a total Timeout is the right bound (the agentcred dialer-style bounds are
// for long-lived streaming bodies, a different class).
var UpstreamClient = &http.Client{Timeout: UpstreamTimeout, Transport: OryTransport}

// DecodeUpstreamJSON decodes one bounded upstream JSON response into out. The
// body is read through a size limit and an oversized response is rejected
// explicitly — json.Decoder over a bare body would happily allocate whatever the
// backend sent (codex round-8 #10).
func DecodeUpstreamJSON(r io.Reader, out any) error {
	return DecodeLimitedJSON(r, MaxUpstreamResponseBytes, out)
}

// DecodeLimitedJSON is DecodeUpstreamJSON with an explicit byte bound — the
// size check runs before the unmarshal, so an oversized body is rejected
// without the decode ever seeing it.
func DecodeLimitedJSON(r io.Reader, max int64, out any) error {
	body, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return err
	}
	if int64(len(body)) > max {
		return ErrUpstreamResponseTooLarge
	}
	return json.Unmarshal(body, out)
}

// HTTPStatusError is DoJSON's unexpected-status error; callers may map specific
// codes (e.g. 404 -> ErrNotFound) via errors.As.
type HTTPStatusError struct {
	Code    int
	Summary string // "METHOD path returned 404 Not Found"
}

func (e *HTTPStatusError) Error() string { return e.Summary }

// DoJSON runs one JSON-over-HTTP call against an Ory/FGA-style API: optional JSON
// body, optional bearer, drain-close for connection reuse, unexpected status ->
// *HTTPStatusError, response decoded into out when non-nil. Shared by the Hydra
// admin store and the OpenFGA checker so request mechanics can't drift.
func DoJSON(ctx context.Context, client *http.Client, method, endpoint, bearer string, body []byte, want int, out any) error {
	return doJSON(ctx, client, method, endpoint, bearer, body, want, out, false)
}

// DoJSONRead is DoJSON for a POST that only reads (an OpenFGA Check). It marks
// the request replayable, so when it lands on a pooled keep-alive connection the
// peer has already dropped (connection reset, EOF before a response) the
// transport resends it on a fresh connection instead of failing it (w4/695).
// Never use it for a write: a write the server applied but whose response was
// lost would be applied twice.
func DoJSONRead(ctx context.Context, client *http.Client, endpoint, bearer string, body []byte, want int, out any) error {
	return doJSON(ctx, client, http.MethodPost, endpoint, bearer, body, want, out, true)
}

// MarkReplayable lets the transport resend a POST that only reads (an OpenFGA
// Check, a Hydra token introspection) when it fails on a pooled keep-alive
// connection the peer has already dropped. net/http replays a non-idempotent
// method on a reused connection only when the request carries an
// Idempotency-Key; a nil value marks it without sending the header. The body
// must be rewindable (http.NewRequest sets GetBody for the usual readers).
// Never use it for a write.
func MarkReplayable(req *http.Request) { req.Header["Idempotency-Key"] = nil }

func doJSON(ctx context.Context, client *http.Client, method, endpoint, bearer string, body []byte, want int, out any, replayable bool) error {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, rdr)
	if err != nil {
		return err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if replayable {
		MarkReplayable(req)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer DrainClose(resp)
	if resp.StatusCode != want {
		return &HTTPStatusError{Code: resp.StatusCode, Summary: method + " " + endpoint + " returned " + resp.Status}
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// TTLCache is the positive-result cache the auth gate and OpenFGA checker share:
// entries expire after their expiry, expired entries are dropped on lookup, and
// at CacheMax the expired are swept before a wholesale reset. The zero value is
// ready to use; set Now before first use to inject a clock.
type TTLCache[V any] struct {
	// Now supplies the current time for Get and Put; nil => time.Now. Injectable
	// so a test can cross an expiry without sleeping.
	Now func() time.Time

	mu     sync.Mutex
	m      map[string]ttlEntry[V]
	flight singleflight.Group
	// loading holds each key whose load runs, valued by the key's epoch at
	// the load's start. An eviction that matches a loading key bumps its
	// epoch, drops the mark and forgets the flight, so a caller arriving
	// after the eviction starts a load of its own instead of joining the
	// pre-eviction flight, and that flight's value caches nothing when it
	// ends (its epoch no longer matches the mark, if a newer load has set
	// one). Callers of the overtaken flight keep its answer: they began
	// before the eviction.
	loading map[string]uint64
	// epoch is a key's eviction count for loads overtaken while loading;
	// entries exist only for keys an eviction overtook, so the map stays
	// bounded by the keys under load at a revocation, not by CacheMax.
	epoch map[string]uint64
}

type ttlEntry[V any] struct {
	v       V
	expires time.Time
}

// NewTTLCache returns an empty TTLCache.
func NewTTLCache[V any]() *TTLCache[V] { return &TTLCache[V]{m: map[string]ttlEntry[V]{}} }

func (c *TTLCache[V]) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Get returns the live value for key, or false if absent/expired.
func (c *TTLCache[V]) Get(key string) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.getLocked(key)
}

// getLocked is Get with c.mu held.
func (c *TTLCache[V]) getLocked(key string) (V, bool) {
	e, ok := c.m[key]
	if !ok {
		var zero V
		return zero, false
	}
	if !c.now().Before(e.expires) {
		delete(c.m, key) // dead entry — don't let it linger until CacheMax
		var zero V
		return zero, false
	}
	return e.v, true
}

// LoadTimeout bounds one collapsed load (Load, SingleFlight): the loader runs
// detached from its callers' contexts, so without it a hung upstream would hold
// its key's flight open indefinitely.
const LoadTimeout = 15 * time.Second

// SingleFlight runs load once for every concurrent caller of key in g and hands
// each the one result. The load runs under context.WithoutCancel (bounded by
// LoadTimeout), so one caller's cancellation or deadline cannot fail the others;
// a caller whose own ctx ends first returns ctx.Err() and leaves the flight to
// the rest. Errors are shared with the callers waiting on that flight, never
// remembered after it.
func SingleFlight[V any](ctx context.Context, g *singleflight.Group, key string, load func(context.Context) (V, error)) (V, error) {
	var zero V
	ch := g.DoChan(key, func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), LoadTimeout)
		defer cancel()
		return load(loadCtx)
	})
	select {
	case r := <-ch:
		if r.Err != nil {
			return zero, r.Err
		}
		v, _ := r.Val.(V)
		return v, nil
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// Load returns the live value for key or, on a miss, runs load once for all
// concurrent callers of the key (SingleFlight) and caches a success for ttl.
// An error is returned and never cached, so the next call asks again.
func (c *TTLCache[V]) Load(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	if v, ok := c.Get(key); ok {
		return v, nil
	}
	return c.loadMissed(ctx, key, ttl, load)
}

// loadMissed answers a caller that missed the cache. A caller that missed it
// while another's load ran, and reaches the flight only after that load
// ended, takes the value it cached rather than loading again; an entry
// evicted in between is gone, so it loads. A load that an eviction of its key
// overtakes answers its callers and caches nothing, so the cache never answers
// from a load older than the eviction; and a caller arriving after that
// eviction does not join the overtaken flight at all (the eviction forgot
// it), so it loads afresh rather than taking the pre-eviction answer. An
// eviction of other keys leaves a load be.
func (c *TTLCache[V]) loadMissed(ctx context.Context, key string, ttl time.Duration, load func(context.Context) (V, error)) (V, error) {
	// Mark the load's intent under the lock, before joining or starting the
	// flight: an eviction can then always see the key as loading, however
	// soon it lands. The mark carries the key's epoch, which the flight's
	// own epoch must still match when the load ends for its value to cache.
	c.mu.Lock()
	if c.loading == nil {
		c.loading = map[string]uint64{}
	}
	epoch := c.epoch[key]
	if _, present := c.loading[key]; !present {
		c.loading[key] = epoch
	}
	c.mu.Unlock()
	return SingleFlight(ctx, &c.flight, key, func(ctx context.Context) (V, error) {
		c.mu.Lock()
		if v, ok := c.getLocked(key); ok {
			if marked, present := c.loading[key]; present && marked == epoch {
				delete(c.loading, key)
			}
			c.mu.Unlock()
			return v, nil
		}
		c.mu.Unlock()
		v, err := load(ctx)
		c.mu.Lock()
		defer c.mu.Unlock()
		marked, present := c.loading[key]
		current := present && marked == epoch
		if current {
			delete(c.loading, key)
		}
		if err == nil && current {
			c.put(key, v, c.now().Add(ttl))
		}
		return v, err
	})
}

// overtakeLocked forgets a loading key's flight and bumps its epoch, so the
// load it overtakes caches nothing and no later caller joins it. It reports
// whether the key was loading. c.mu must be held, and the Forget happens
// under it: a caller joining a flight marks its intent under the same lock,
// so it either joined before the eviction (its answer linearizes before it)
// or arrives after the Forget and starts a load of its own.
func (c *TTLCache[V]) overtakeLocked(key string) bool {
	if _, loading := c.loading[key]; !loading {
		return false
	}
	if c.epoch == nil {
		c.epoch = map[string]uint64{}
	}
	c.epoch[key]++
	delete(c.loading, key)
	c.flight.Forget(key)
	return true
}

// Delete evicts key immediately, regardless of its expiry — the counterpart to
// Put for a cached positive answer that must not survive a state change no
// timer alone can observe (e.g. the resource the key resolves to is deleted
// mid-TTL). A no-op if key isn't cached.
func (c *TTLCache[V]) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.overtakeLocked(key)
	delete(c.m, key)
}

// DeleteIf evicts every entry whose value matches. It is intentionally a
// cache-sized linear scan: callers use it for rare upstream revocations where
// all cached aliases of one logical credential must disappear atomically.
func (c *TTLCache[V]) DeleteIf(match func(V) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A value still loading cannot be matched: every loading key is
	// overtaken, so none of them caches and no later caller joins them.
	for key := range c.loading {
		c.overtakeLocked(key)
	}
	for key, entry := range c.m {
		if match(entry.v) {
			delete(c.m, key)
		}
	}
}

// DeleteKeyIf is DeleteIf's key-side twin: it evicts every entry whose KEY
// matches — for revocations where the state change is visible only in the key
// (e.g. every cached authz decision for one subject, round-6 #16). The same
// rare-event linear-scan tradeoff as DeleteIf.
func (c *TTLCache[V]) DeleteKeyIf(match func(string) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.loading {
		if match(key) {
			c.overtakeLocked(key)
		}
	}
	for key := range c.m {
		if match(key) {
			delete(c.m, key)
		}
	}
}

// Sweep evicts every expired entry now, for a cache whose values (credentials,
// say) must not sit in memory until their key is asked for again or the cache
// fills up. A linear scan, like DeleteIf.
func (c *TTLCache[V]) Sweep() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sweepLocked()
}

func (c *TTLCache[V]) sweepLocked() {
	now := c.now()
	for key, entry := range c.m {
		if !now.Before(entry.expires) {
			delete(c.m, key)
		}
	}
}

// Put caches v until the given expiry (callers may clamp below PositiveTTL, e.g.
// to a token's own exp).
func (c *TTLCache[V]) Put(key string, v V, expires time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.put(key, v, expires)
}

// put is Put with c.mu held.
func (c *TTLCache[V]) put(key string, v V, expires time.Time) {
	if len(c.m) >= CacheMax {
		c.sweepLocked() // the expired go before the live are nuked
		if len(c.m) >= CacheMax {
			c.m = map[string]ttlEntry[V]{}
		}
	}
	if c.m == nil {
		c.m = map[string]ttlEntry[V]{}
	}
	c.m[key] = ttlEntry[V]{v: v, expires: expires}
}

// ErrorStatus is the HTTP status WriteErr answers err with (a timeout aside),
// for a surface that reports an error after its own headers are sent, such as
// an event stream's error event.
func ErrorStatus(err error) int {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrUnavailable):
		return http.StatusServiceUnavailable
	case errors.Is(err, ErrBadRequest):
		return http.StatusBadRequest
	case errors.Is(err, ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, ErrConflict), errors.Is(err, ErrBillingEnforced):
		return http.StatusConflict
	case errors.Is(err, ErrPaymentRequired):
		return http.StatusPaymentRequired
	case errors.Is(err, ErrGone):
		return http.StatusGone
	case errors.Is(err, ErrTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, ErrTooManyRequests):
		return http.StatusTooManyRequests
	}
	return http.StatusInternalServerError
}

// ErrorReply is the status, public message and machine code WriteErr answers
// err with, timeout included, for a surface that reports an error after its
// own headers are sent.
func ErrorReply(err error) (status int, message, code string) {
	if timedOut(err) {
		return http.StatusServiceUnavailable, RequestTimedOutMessage, RequestTimeoutCode
	}
	status, message = ErrorStatus(err), "internal error"
	if IsPublicError(err) {
		message = restMessage(err)
	}
	var ce *CodedError
	if errors.As(err, &ce) {
		code = ce.Code
	}
	return status, message, code
}

// BoolField is an optional JSON boolean that, unlike *bool, tells an explicit
// null from an omitted key: a null is refused, as GraphQL and MCP refuse it,
// instead of reading as "leave it alone" (w2/118). Use it for a field no
// pinned Render schema declares, whose null nothing else refuses.
type BoolField struct {
	value *bool
}

// UnmarshalJSON takes a boolean and refuses null and every other type.
func (b *BoolField) UnmarshalJSON(data []byte) error {
	var v bool
	if string(bytes.TrimSpace(data)) == "null" || json.Unmarshal(data, &v) != nil {
		return errors.New("must be a boolean")
	}
	b.value = &v
	return nil
}

// Ptr is the value, nil when the key was omitted.
func (b BoolField) Ptr() *bool { return b.value }

// StringField is BoolField for a string: an explicit null or a non-string is
// refused instead of reading as an omission (w2/120).
type StringField struct {
	value *string
}

// UnmarshalJSON takes a string and refuses null and every other type.
func (f *StringField) UnmarshalJSON(data []byte) error {
	var v string
	if string(bytes.TrimSpace(data)) == "null" || json.Unmarshal(data, &v) != nil {
		return errors.New("must be a string")
	}
	f.value = &v
	return nil
}

// Ptr is the value, nil when the key was omitted.
func (f StringField) Ptr() *string { return f.value }

// StringListField is a JSON array of strings that, unlike []string, refuses an
// explicit null instead of reading it as the empty list (w2/124): a PUT that
// replaces a list says what the list becomes. An omitted key stays empty.
type StringListField []string

// UnmarshalJSON takes an array of strings and refuses null and every other type.
func (f *StringListField) UnmarshalJSON(data []byte) error {
	var v []string
	if string(bytes.TrimSpace(data)) == "null" || json.Unmarshal(data, &v) != nil {
		return errors.New("must be an array of strings")
	}
	*f = v
	return nil
}
