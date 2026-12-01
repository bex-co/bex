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

import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { currentPeriod, projectMonthEnd } from "../charges";
import { isFuturePeriod } from "../invoice-view";
import { periodFor, periodMonthLabel } from "../period";

// w4/763: bex-api bills by the UTC month. Three hours into December in UTC it
// is still November 30 in Los Angeles, the window where the Billing page
// labelled December's charges "November" by reading the browser's month.
const DEC_1_0300Z = new Date("2026-12-01T03:00:00Z");
// The other side of the boundary: still November in UTC, already December in
// Tokyo.
const NOV_30_2100Z = new Date("2026-11-30T21:00:00Z");

describe.each(["America/Los_Angeles", "UTC", "Asia/Tokyo"])(
  "the billing month in %s is bex-api's UTC month (w4/763)",
  (zone) => {
    let previous: string | undefined;
    beforeEach(() => {
      previous = process.env.TZ;
      process.env.TZ = zone;
    });
    afterEach(() => {
      if (previous === undefined) delete process.env.TZ;
      else process.env.TZ = previous;
    });

    it("names the UTC month as the live period", () => {
      expect(currentPeriod(DEC_1_0300Z)).toBe("2026-12");
      expect(currentPeriod(NOV_30_2100Z)).toBe("2026-11");
      expect(currentPeriod(new Date("2026-12-31T23:30:00Z"))).toBe("2026-12");
      expect(currentPeriod(new Date("2027-01-01T00:30:00Z"))).toBe("2027-01");
    });

    it("labels the live period with the UTC month's name", () => {
      expect(periodMonthLabel(currentPeriod(DEC_1_0300Z), "en")).toBe(
        "December",
      );
      expect(periodMonthLabel(currentPeriod(NOV_30_2100Z), "en")).toBe(
        "November",
      );
    });

    it("counts the month picker's past months back from the UTC month", () => {
      expect(
        [1, 2, 3, 4, 5].map((back) => periodFor(back, DEC_1_0300Z)),
      ).toEqual(["2026-11", "2026-10", "2026-09", "2026-08", "2026-07"]);
      expect(periodFor(0, NOV_30_2100Z)).toBe("2026-11");
      expect(periodFor(1, new Date("2027-01-01T03:00:00Z"))).toBe("2026-12");
      expect(periodFor(13, new Date("2027-01-01T03:00:00Z"))).toBe("2025-12");
    });

    it("treats only months after the UTC month as future", () => {
      expect(isFuturePeriod("2026-12", DEC_1_0300Z)).toBe(false);
      expect(isFuturePeriod("2026-12", NOV_30_2100Z)).toBe(true);
    });

    it("projects the estimate over the UTC month, from its 1st", () => {
      // Three of December's 744 hours gone with $1 spent ⇒ $248 by its end.
      // Over Los Angeles' November it was ~$1.00, as if the month were over.
      expect(projectMonthEnd(1, DEC_1_0300Z)).toBeCloseTo(248, 6);
      // 717 of November's 720 hours gone.
      expect(projectMonthEnd(717, NOV_30_2100Z)).toBeCloseTo(720, 6);
    });
  },
);
