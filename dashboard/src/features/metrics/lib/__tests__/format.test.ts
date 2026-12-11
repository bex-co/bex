import { describe, it, expect } from "vitest";
import {
  formatDiskCapacity,
  formatMetricValue,
  formatMetricShort,
  axisTickValues,
  formatAxisTickLabels,
  METRIC_LABELS,
} from "../format";
import { translator } from "@/test/translator";

const en = translator("en");

describe("formatMetricValue", () => {
  it("formats cpu as cores to 3 decimal places", () => {
    expect(formatMetricValue("cpu", 0.033, en)).toBe("0.033 cores");
    expect(formatMetricValue("cpu", 0, en)).toBe("0.000 cores");
  });

  it("words the CPU unit in zh (w4/566)", () => {
    expect(formatMetricValue("cpu", 0.1, translator("zh"))).toBe("0.100 核");
  });

  it("formats bytes, choosing a unit by magnitude", () => {
    expect(formatMetricValue("bytes", 512, en)).toBe("512 B");
    expect(formatMetricValue("bytes", 1024, en)).toBe("1 KiB");
    expect(formatMetricValue("bytes", 415 * 1024 * 1024, en)).toBe("415 MiB");
    expect(formatMetricValue("bytes", 2 * 1024 * 1024 * 1024, en)).toBe(
      "2 GiB",
    );
  });

  it("formats GraphQL bandwidth MB using binary byte units", () => {
    expect(formatMetricValue("MB", 512 / 1024, en)).toBe("512 KiB");
    expect(formatMetricShort("MB", 2048)).toBe("2.0 GiB");
  });

  it("formats seconds as whole milliseconds", () => {
    expect(formatMetricValue("seconds", 0.095, en)).toBe("95 ms");
    expect(formatMetricValue("seconds", 1.5804, en)).toBe("1580 ms");
  });

  it("formats percentage to one decimal place", () => {
    expect(formatMetricValue("percentage", 42.567, en)).toBe("42.6%");
  });

  it("formats count, collapsing to K above 1000", () => {
    expect(formatMetricValue("count", 1, en)).toBe("1");
    expect(formatMetricValue("count", 1.1, en)).toBe("1.1");
    expect(formatMetricValue("count", 2500, en)).toBe("2.5K");
  });

  it("falls back to a bare string for an unknown unit", () => {
    expect(formatMetricValue("frobs", 7, en)).toBe("7");
  });
});

describe("formatMetricShort", () => {
  it("is more compact than formatMetricValue for the same unit", () => {
    // Axis/tooltip labels drop the unit suffix noise formatMetricValue keeps.
    expect(formatMetricShort("cpu", 0.033)).toBe("0.03");
    expect(formatMetricShort("bytes", 415 * 1024 * 1024).length).toBeLessThan(
      formatMetricValue("bytes", 415 * 1024 * 1024, en).length + 4,
    );
    expect(formatMetricShort("seconds", 0.095)).toBe("95ms");
    expect(formatMetricShort("percentage", 42.567)).toBe("43%");
  });
});

// w4/296: a lightly used service's captured samples (CPU Total in cores,
// CPU/Memory Percentage) must never print as an exact zero.
describe("small positive CPU/percentage values", () => {
  it("keeps three significant digits where the fixed precision rounds to zero", () => {
    expect(formatMetricShort("cpu", 0.0002505198684260272)).toBe("0.000251");
    expect(formatMetricShort("cpu", 0.0001252599342130136)).toBe("0.000125");
    expect(formatMetricShort("percentage", 0.070953369140625)).toBe("0.0710%");
    expect(formatMetricShort("percentage", 0.0354766845703125)).toBe("0.0355%");
    expect(formatMetricValue("cpu", 0.0002505198684260272, en)).toBe(
      "0.000251 cores",
    );
    expect(formatMetricValue("percentage", 0.0354766845703125, en)).toBe(
      "0.0355%",
    );
  });

  it("yields distinct min/mid/max ticks for the captured domains", () => {
    for (const [unit, max] of [
      ["cpu", 0.0002505198684260272],
      ["percentage", 0.2505198684260272],
      ["percentage", 0.070953369140625],
    ] as const) {
      const ticks = [0, max / 2, max].map((v) => formatMetricShort(unit, v));
      expect(new Set(ticks).size).toBe(3);
    }
  });

  it("bounds unusually tiny values instead of padding zeros", () => {
    expect(formatMetricShort("cpu", 1.234e-9)).toBe("1.23e-9");
    expect(formatMetricShort("percentage", -0.0004)).toBe("-0.000400%");
  });

  it("keeps ordinary magnitudes and true zero on the fixed convention", () => {
    expect(formatMetricShort("cpu", 0)).toBe("0.00");
    expect(formatMetricShort("cpu", 0.005)).toBe("0.01");
    expect(formatMetricShort("percentage", 0)).toBe("0%");
    expect(formatMetricShort("percentage", 0.5)).toBe("1%");
    expect(formatMetricValue("percentage", 0, en)).toBe("0.0%");
    expect(formatMetricValue("percentage", 0.1, en)).toBe("0.1%");
    expect(formatMetricValue("cpu", 0.0005, en)).toBe("0.001 cores");
  });

  it("leaves bytes, seconds, count, and unknown units unchanged", () => {
    expect(formatMetricShort("bytes", 0.4)).toBe("0 B");
    expect(formatMetricShort("seconds", 0.0001)).toBe("0ms");
    expect(formatMetricShort("count", 0.01)).toBe("0.0");
    expect(formatMetricValue("seconds", 0.0001, en)).toBe("0 ms");
  });
});

describe("formatAxisTickLabels (w4/381)", () => {
  it("gives a narrow percentage axis three distinct labels", () => {
    expect(formatAxisTickLabels("percentage", [0, 0.7, 1.4])).toEqual([
      "0.0%",
      "0.7%",
      "1.4%",
    ]);
  });

  it("keeps ordinary magnitudes on the compact labels", () => {
    expect(formatAxisTickLabels("percentage", [0, 50, 100])).toEqual([
      "0%",
      "50%",
      "100%",
    ]);
    expect(formatAxisTickLabels("cpu", [0, 0.5, 1])).toEqual([
      "0.00",
      "0.50",
      "1.00",
    ]);
  });

  it("separates narrow cpu, bytes and count ranges", () => {
    expect(formatAxisTickLabels("cpu", [0, 1.004, 1.005])).toEqual([
      "0.000",
      "1.004",
      "1.005",
    ]);
    expect(formatAxisTickLabels("bytes", [100.2, 100.4, 100.6])).toEqual([
      "100.20 B",
      "100.40 B",
      "100.60 B",
    ]);
    expect(formatAxisTickLabels("count", [0, 1.01, 1.04])).toEqual([
      "0.00",
      "1.01",
      "1.04",
    ]);
  });

  it("keeps a flat axis on its single repeated label", () => {
    expect(formatAxisTickLabels("percentage", [0, 0, 0])).toEqual([
      "0%",
      "0%",
      "0%",
    ]);
  });

  // w3-routine/244: a top between half and one step of the base precision
  // labelled `1%` beside a three-digit midpoint.
  it("gives a top just under one base step the same precision as its midpoint", () => {
    expect(formatAxisTickLabels("percentage", [0, 0.458, 0.916])).toEqual([
      "0.0%",
      "0.5%",
      "0.9%",
    ]);
    expect(formatAxisTickLabels("cpu", [0, 0.0046, 0.0092])).toEqual([
      "0.000",
      "0.005",
      "0.009",
    ]);
  });

  it("puts an axis of only sub-step ticks on one fixed precision", () => {
    expect(formatAxisTickLabels("percentage", [0, 0.11, 0.22])).toEqual([
      "0.0%",
      "0.1%",
      "0.2%",
    ]);
    expect(
      formatAxisTickLabels("percentage", [0, 0.0354766845703125, 0.0709533]),
    ).toEqual(["0.00%", "0.04%", "0.07%"]);
  });

  it("keeps the compact labels past the cap rather than print a nonzero tick as zero", () => {
    expect(formatAxisTickLabels("cpu", [0, 6e-10, 1.2e-9])).toEqual([
      "0.00",
      "6.00e-10",
      "1.20e-9",
    ]);
  });
});

describe("METRIC_LABELS", () => {
  it("covers every metric id bex-api exposes", () => {
    expect(Object.keys(METRIC_LABELS).sort()).toEqual(
      [
        "bandwidth",
        "cpu",
        "cpu_limit",
        "cpu_target",
        "http_latency",
        "http_requests",
        "instance_count",
        "memory",
        "memory_limit",
        "memory_target",
      ].sort(),
    );
  });
});

describe("axisTickValues (w4/382)", () => {
  it("keeps count gridlines whole", () => {
    expect(axisTickValues("count", 0, 1)).toEqual([0, 1]);
    expect(axisTickValues("count", 0, 3)).toEqual([0, 2, 3]);
    expect(axisTickValues("count", 0, 10)).toEqual([0, 5, 10]);
    expect(axisTickValues("count", 0, 1500)).toEqual([0, 750, 1500]);
    expect(axisTickValues("count", 0, 0)).toEqual([0, 0, 0]);
  });

  it("leaves other units on the plain midpoint", () => {
    expect(axisTickValues("percentage", 0, 1)).toEqual([0, 0.5, 1]);
    expect(axisTickValues("cpu", 0, 3)).toEqual([0, 1.5, 3]);
  });
});

// w4/513: a provisioned disk size reads in the GB the plan and autoscaling copy
// use, never GiB beside "1 GB current".
describe("formatDiskCapacity", () => {
  const GIB = 1024 ** 3;
  it("states whole and fractional provisioned sizes in GB", () => {
    expect(formatDiskCapacity(GIB)).toBe("1 GB");
    expect(formatDiskCapacity(16 * GIB)).toBe("16 GB");
    expect(formatDiskCapacity(1.5 * GIB)).toBe("1.5 GB");
  });
  it("keeps the byte formatter below one GB", () => {
    expect(formatDiskCapacity(512 * 1024 ** 2)).toBe("512 MiB");
    expect(formatDiskCapacity(10 * 1024)).toBe("10 KiB");
  });
});
