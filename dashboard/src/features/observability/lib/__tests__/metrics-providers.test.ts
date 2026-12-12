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

  it("gives the dropdown providers Render's URLs", () => {
    const urls = (v: string) =>
      METRICS_PROVIDERS.find((p) => p.value === v)?.url.options?.map(
        (o) => o.url,
      );
    expect(urls("DATADOG")).toEqual([
      "https://api.datadoghq.com/api/v2/series",
      "https://api.us3.datadoghq.com/api/v2/series",
      "https://api.us5.datadoghq.com/api/v2/series",
      "https://api.datadoghq.eu/api/v2/series",
    ]);
    expect(urls("HONEYCOMB")).toEqual([
      "https://api.honeycomb.io",
      "https://api.eu1.honeycomb.io",
    ]);
    expect(urls("NEW_RELIC")).toEqual([
      "https://otlp.nr-data.net:4317",
      "https://otlp.eu01.nr-data.net:4317",
    ]);
    expect(urls("LOGFIRE")).toEqual(["https://logfire-us.pydantic.dev"]);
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

  it("requires an https:// URL, as the API's CheckURL does", () => {
    expect(metricsUrlError("CUSTOM", "")).toBe("observability.metricsRequired");
    expect(metricsUrlError("CUSTOM", "nope")).toBe(
      "observability.metricsUrlInvalid",
    );
    expect(metricsUrlError("CUSTOM", "ftp://x.example")).toBe(
      "observability.metricsUrlInvalid",
    );
    expect(metricsUrlError("CUSTOM", "http://x.example:8000")).toBe(
      "observability.metricsUrlInvalid",
    );
    expect(metricsUrlError("CUSTOM", "https://x.example:8000")).toBeNull();
  });
});
