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

import { currentPeriod } from "./charges";

/** Period string "YYYY-MM" for the month that is `monthsBack` months before
 *  `now`, counted in bex-api's UTC months as `currentPeriod` is. */
export function periodFor(monthsBack: number, now: Date = new Date()): string {
  return currentPeriod(
    new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - monthsBack, 1)),
  );
}

/** Human-readable label for a "YYYY-MM" period string in the dashboard
 *  language: "November 2026", "2026年11月". */
export function periodLabel(period: string, language: string): string {
  return periodDate(period).toLocaleString(language, {
    month: "long",
    year: "numeric",
  });
}

/** The month alone of a "YYYY-MM" period: "November", "11月". */
export function periodMonthLabel(period: string, language: string): string {
  return periodDate(period).toLocaleString(language, { month: "long" });
}

function periodDate(period: string): Date {
  const [year, month] = period.split("-").map(Number);
  return new Date(year!, month! - 1, 1);
}
