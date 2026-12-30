import { describe, expect, it } from "vitest";
import {
  METRICS_PROVIDERS,
  metricsUrlError,
  normalizeMetricsUrl,
} from "@/features/observability/lib/metrics-providers";

describe("the providers", () => {
  it("lists Render's nine, by name with Custom last", () => {
    expect(METRICS_PROVIDERS.map((p) => p.name)).toEqual([
      "Better Stack",
      "Datadog",
      "Grafana Cloud",
      "Groundcover",
      "Honeycomb",
      "New Relic",
      "Pydantic Logfire",
      "SigNoz",
      "Custom",
    ]);
  });

  it("gives the dropdown providers Render's choices, in its order", () => {
    const choices = Object.fromEntries(
      METRICS_PROVIDERS.filter((p) => p.url.options).map((p) => [
        p.value,
        p.url.options?.map((o) => [o.label, o.url]),
      ]),
    );
    expect(choices).toEqual({
      DATADOG: [
        ["US1 - datadoghq.com", "https://api.datadoghq.com/api/v2/series"],
        [
          "US3 - us3.datadoghq.com",
          "https://api.us3.datadoghq.com/api/v2/series",
        ],
        [
          "US5 - us5.datadoghq.com",
          "https://api.us5.datadoghq.com/api/v2/series",
        ],
        ["EU1 - datadoghq.eu", "https://api.datadoghq.eu/api/v2/series"],
      ],
      HONEYCOMB: [
        ["US - api.honeycomb.io", "https://api.honeycomb.io"],
        ["EU - api.eu1.honeycomb.io", "https://api.eu1.honeycomb.io"],
      ],
      NEW_RELIC: [
        ["US - otlp.nr-data.net", "https://otlp.nr-data.net:4317"],
        ["EU - otlp.eu01.nr-data.net", "https://otlp.eu01.nr-data.net:4317"],
      ],
      LOGFIRE: [
        ["US - logfire-us.pydantic.dev", "https://logfire-us.pydantic.dev"],
      ],
    });
  });
});

describe("the URL", () => {
  it("gives a Better Stack host its https://", () => {
    expect(
      normalizeMetricsUrl("BETTER_STACK", " s1.eu.betterstackdata.com "),
    ).toBe("https://s1.eu.betterstackdata.com");
    expect(normalizeMetricsUrl("CUSTOM", "s1.eu.betterstackdata.com")).toBe(
      "s1.eu.betterstackdata.com",
    );
  });

  it("requires a URL that is http(s)", () => {
    expect(metricsUrlError("CUSTOM", "")).toBe("observability.metricsRequired");
    expect(metricsUrlError("CUSTOM", "nope")).toBe(
      "observability.metricsUrlInvalid",
    );
    expect(metricsUrlError("CUSTOM", "ftp://x.example")).toBe(
      "observability.metricsUrlInvalid",
    );
    expect(metricsUrlError("CUSTOM", "https://x.example:8000")).toBeNull();
  });
});
