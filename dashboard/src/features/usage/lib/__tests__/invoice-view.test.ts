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

import { describe, expect, it } from "vitest";
import {
  buildInvoiceCsv,
  escapeCsvCell,
  invoiceCsvFileName,
  invoicePeriod,
  isFuturePeriod,
  isInvoiceUnpaid,
  parsePendingInvoicePeriod,
  pendingInvoiceViewHref,
} from "../invoice-view";
import { groupByCategory } from "../charges";

describe("invoice-view helpers (w3/149)", () => {
  describe("parsePendingInvoicePeriod", () => {
    it("parses Render's English month names case-insensitively", () => {
      expect(parsePendingInvoicePeriod("November", "2026")).toEqual({
        period: "2026-11",
        monthName: "November",
        yearNumber: 2026,
      });
      expect(parsePendingInvoicePeriod("january", "2025")).toEqual({
        period: "2025-01",
        monthName: "January",
        yearNumber: 2025,
      });
      expect(parsePendingInvoicePeriod("DECEMBER", "2026")).toEqual({
        period: "2026-12",
        monthName: "December",
        yearNumber: 2026,
      });
    });

    it.each([
      ["Nov", "2026"],
      ["11", "2026"],
      ["bogus", "2026"],
      ["November", "26"],
      ["November", "abcd"],
      ["November", "1999"],
      ["November", "2101"],
      [undefined, "2026"],
      ["November", undefined],
    ])("rejects invalid (%s, %s)", (month, year) => {
      expect(parsePendingInvoicePeriod(month, year)).toBeNull();
    });
  });

  it("detects future periods relative to now", () => {
    const now = new Date(2026, 10, 29); // Nov 2026
    expect(isFuturePeriod("2026-10", now)).toBe(false);
    expect(isFuturePeriod("2026-11", now)).toBe(false);
    expect(isFuturePeriod("2026-12", now)).toBe(true);
    expect(isFuturePeriod("2027-01", now)).toBe(true);
  });

  it("extracts YYYY-MM from an invoice's periodStart", () => {
    expect(invoicePeriod({ periodStart: "2026-10-01T00:00:00Z" })).toBe(
      "2026-10",
    );
    expect(invoicePeriod({ periodStart: "" })).toBeNull();
    expect(invoicePeriod({ periodStart: "not-a-date" })).toBeNull();
  });

  it("classifies unpaid invoice statuses consistently with InvoiceHistoryCard", () => {
    expect(isInvoiceUnpaid({ status: "OPEN" })).toBe(true);
    expect(isInvoiceUnpaid({ status: "UNCOLLECTIBLE" })).toBe(true);
    expect(isInvoiceUnpaid({ status: "PAID" })).toBe(false);
    expect(isInvoiceUnpaid({ status: "VOID" })).toBe(false);
  });

  it("builds canonical pending-invoice URLs", () => {
    expect(pendingInvoiceViewHref("2026-11")).toBe(
      "/pending-invoice/November/2026/view",
    );
    expect(pendingInvoiceViewHref("bad")).toBeNull();
  });

  it("escapes CSV cells per RFC 4180 and sanitizes filenames", () => {
    expect(escapeCsvCell("plain")).toBe("plain");
    expect(escapeCsvCell('a, "b"')).toBe('"a, ""b"""');
    expect(escapeCsvCell("line1\nline2")).toBe('"line1\nline2"');
    expect(invoiceCsvFileName("2026-10")).toBe("download-2026-10.csv");
  });

  it("exports Render's CSV header and charge rows", () => {
    const categories = groupByCategory([
      {
        serviceId: "srv-1",
        serviceName: 'api, "prod"',
        deleted: false,
        resourceKind: "service",
        costUsd: "7.00",
        charges: [
          {
            kind: "instance_seconds",
            tier: "starter",
            unit: "hr",
            rateUsd: "0.0097",
            quantity: "720",
            costUsd: "7.00",
          },
        ],
      },
    ]);
    const csv = buildInvoiceCsv("2026-10", categories, {
      category: () => "Services",
      charge: () => "Compute",
      rate: (c) => `$${c.rateUsd}/${c.unit}`,
      cost: (v) => `$${v}`,
    });
    expect(csv).toBe(
      [
        "invoice_date,charge_type,name,charge,rate,usage,cost",
        '2026-10,Services,"api, ""prod""",Compute (starter),$0.0097/hr,720 hr,$7.00',
      ].join("\n"),
    );
  });
});
