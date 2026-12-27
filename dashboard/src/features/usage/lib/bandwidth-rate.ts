// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

/**
 * The price in USD of a GB of outbound bandwidth beyond the plan's allowance.
 * bex-api bills it from `pricing.yaml`'s `bandwidth.usdPerByte`, and
 * `bandwidth-rate.test.ts` keeps this copy equal to it.
 */
export const BANDWIDTH_USD_PER_GB = "0.015";
