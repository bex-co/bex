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

import "slices"

// requestlabels.go is the vocabulary of the request log's `status` and
// `method` stream labels. The log shipper takes both from a fixed set
// (deploy/gitops/base/log-shipper.yaml, request_logs), so that a service has
// at most 304 request streams: 38 values of one times 8 of the other.
// A line always holds the code and the method themselves (RequestStatusField,
// RequestMethodField), and a reader that names one reads it from there
// wherever the label stands for several.

// requestStatusCodes are the codes that label a line as they are. A stored
// line from before the set may carry any other code too.
var requestStatusCodes = []string{
	"0", // the client left before an answer began
	"101",
	"200", "201", "202", "204", "206",
	"301", "302", "303", "304", "307", "308",
	"400", "401", "403", "404", "405", "409", "410", "413", "415", "422", "429", "499",
	"500", "502", "503", "504",
}

// requestStatusClasses label a line whose code is none of requestStatusCodes,
// by the code's first digit. `4..` and `4*` match a class and its codes alike,
// so a filter on a whole class needs no line.
var requestStatusClasses = []string{"1xx", "2xx", "3xx", "4xx", "5xx", "6xx", "7xx", "8xx", "9xx"}

// requestMethods are the methods that label a line as they are.
var requestMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

const (
	// RequestOtherMethod labels a line whose method is none of requestMethods.
	RequestOtherMethod = "other"
	// RequestStatusClassPattern matches the status labels that stand for a
	// class, as a LogQL or PromQL regex.
	RequestStatusClassPattern = "[1-9]xx"
	// RequestStatusField and RequestMethodField are the access record's own
	// fields of the code and the method.
	RequestStatusField = "DownstreamStatus"
	RequestMethodField = "RequestMethod"
)

// RequestStatusClasses are the values of `status` that stand for a class.
func RequestStatusClasses() []string { return slices.Clone(requestStatusClasses) }

// RequestStatusLabel is the `status` label of a line that answered code, a
// three-digit code or 0.
func RequestStatusLabel(code string) string {
	if code == "" || slices.Contains(requestStatusCodes, code) {
		return code
	}
	return code[:1] + "xx"
}

// RequestStatusInLine reports whether code, the `code` of an edge series, says
// less than the request log's lines do or may count what they do: a class, or
// an unlisted code itself, which an earlier build of the edge still names. A
// gRPC status, 0 to 16, is neither.
func RequestStatusInLine(code string) bool {
	return len(code) == 3 && !slices.Contains(requestStatusCodes, code)
}

// RequestMethodLabel is the `method` label of a line asked with method.
func RequestMethodLabel(method string) string {
	if slices.Contains(requestMethods, method) {
		return method
	}
	return RequestOtherMethod
}
