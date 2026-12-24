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

package coretest

// LimitRefusal is the sentence every surface answers a list's limit n outside
// 1 to 100 with: the words Render's live REST lists answer (read 2026-12-23,
// w6/361), which GraphQL and MCP answer too.
func LimitRefusal(n int) string {
	switch {
	case n < 0:
		return "invalid limit: negative"
	case n == 0:
		return "limit must be greater than 0"
	default:
		return "invalid limit: too large"
	}
}
