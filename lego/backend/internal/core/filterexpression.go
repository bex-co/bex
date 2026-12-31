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
	"errors"
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
)

// FilterExpression reports the RE2 regular expression a `/…/` value of a log
// filter holds, the form Render's log reads and its metrics path suggestions
// take beside a literal and a `*` wildcard.
func FilterExpression(v string) (string, bool) {
	if len(v) >= 3 && strings.HasPrefix(v, "/") && strings.HasSuffix(v, "/") {
		return v[1 : len(v)-1], true
	}
	return "", false
}

// CheckFilterExpression refuses a `/…/` value of filter whose expression does
// not compile, instead of letting the search silently match nothing.
func CheckFilterExpression(filter, v string) error {
	if body, ok := FilterExpression(v); ok {
		if _, err := regexp.Compile(body); err != nil {
			return FilterExpressionRefusal(filter, err)
		}
	}
	return nil
}

// FilterExpressionRefusal is the 400 for a `/…/` filter value that does not
// compile. It names the filter and what RE2 objected to (syntax.ErrorCode, a
// fixed phrase such as "missing closing ]"), never the value: regexp's own
// error quotes the expression, which may be a secret pasted into the filter
// (w34-routine/436, w22/m1214).
func FilterExpressionRefusal(filter string, err error) error {
	var synErr *syntax.Error
	if errors.As(err, &synErr) {
		return fmt.Errorf("%w: invalid %s filter: a /…/ value must be an RE2 regular expression (%s)", ErrBadRequest, filter, synErr.Code)
	}
	return fmt.Errorf("%w: invalid %s filter: a /…/ value must be an RE2 regular expression", ErrBadRequest, filter)
}
