/**
 * The nine metrics stream providers and each one's fields, as Render's Add
 * Metrics Stream dialog has them (docs/render-artifacts/observability-page.md).
 * Field names and help are the provider's own vocabulary, kept as Render words
 * them.
 */
export type MetricsProvider =
  | "BETTER_STACK"
  | "DATADOG"
  | "GRAFANA"
  | "GROUNDCOVER"
  | "HONEYCOMB"
  | "LOGFIRE"
  | "NEW_RELIC"
  | "SIGNOZ"
  | "CUSTOM";

export interface ProviderUrlField {
  label: string;
  help: string;
  /**
   * A dropdown's choices, each naming its region and host in Render's words;
   * absent when the field is free text.
   */
  options?: { label: string; url: string }[];
  placeholder?: string;
}

export interface ProviderSpec {
  value: MetricsProvider;
  name: string;
  url: ProviderUrlField;
  token: { label: string; help: string; placeholder: string };
}

export const METRICS_STREAMS_DOCS =
  "https://bex.co/docs/platform/metrics-streams";

const SPECS: Record<MetricsProvider, Omit<ProviderSpec, "value">> = {
  BETTER_STACK: {
    name: "Better Stack",
    url: {
      label: "Ingesting host",
      help: "Learn where to find this in the Better Stack documentation.",
      placeholder: "e.g. s1234.eu-nbg-2.betterstackdata.com",
    },
    token: {
      label: "Source token",
      help: "Find this token in the Betterstack source tokens page.",
      placeholder: "e.g. 7vQ2mXk9LbNcRtYwZ3AdEfGh",
    },
  },
  DATADOG: {
    name: "Datadog",
    url: {
      label: "Datadog site",
      help: "Find more info in the Datadog doc link.",
      options: [
        {
          label: "US1 - datadoghq.com",
          url: "https://api.datadoghq.com/api/v2/series",
        },
        {
          label: "US3 - us3.datadoghq.com",
          url: "https://api.us3.datadoghq.com/api/v2/series",
        },
        {
          label: "US5 - us5.datadoghq.com",
          url: "https://api.us5.datadoghq.com/api/v2/series",
        },
        {
          label: "EU1 - datadoghq.eu",
          url: "https://api.datadoghq.eu/api/v2/series",
        },
      ],
    },
    token: {
      label: "API key",
      help: "Generate this key in the Datadog Organization Settings",
      placeholder: "e.g. 3f9a1c7e5b2d4a6c8e0f1a3b5c7d9e2f",
    },
  },
  GRAFANA: {
    name: "Grafana Cloud",
    url: {
      label: "Endpoint",
      help: "Generate in the Grafana Cloud Portal.",
      placeholder: "e.g. https://otlp-gateway-prod-eu-west-0.grafana.net/otlp",
    },
    token: {
      label: "API Token",
      help: "Your Grafana Cloud API token.",
      placeholder: "e.g. glc_eyJvIjoiMTIzNDU2In0",
    },
  },
  GROUNDCOVER: {
    name: "Groundcover",
    url: {
      label: "Endpoint",
      help: "Find the endpoint in your Groundcover ingestion keys settings.",
      placeholder: "e.g. https://xxx.platform.grcv.io",
    },
    token: {
      label: "Ingestion key",
      help: "Generate this key in your Groundcover ingestion keys settings.",
      placeholder: "e.g. gc_8Hk2Pq7XyZ1mNw4B",
    },
  },
  HONEYCOMB: {
    name: "Honeycomb",
    url: {
      label: "Region",
      help: "Find more info in the Honeycomb OTLP guide.",
      options: [
        { label: "US - api.honeycomb.io", url: "https://api.honeycomb.io" },
        {
          label: "EU - api.eu1.honeycomb.io",
          url: "https://api.eu1.honeycomb.io",
        },
      ],
    },
    token: {
      label: "API key",
      help: "See where to find your Honeycomb Ingest API key.",
      placeholder: "e.g. hcaik_01abcdefghjkmnpqrstvwxyz",
    },
  },
  LOGFIRE: {
    name: "Pydantic Logfire",
    url: {
      label: "Endpoint",
      help: "Find more info in the Pydantic Logfire documentation.",
      options: [
        {
          label: "US - logfire-us.pydantic.dev",
          url: "https://logfire-us.pydantic.dev",
        },
      ],
    },
    token: {
      label: "Write token",
      help: "Generate this token in your Pydantic Logfire project settings.",
      placeholder: "e.g. pylf_v1_us_0AbCdEfGhIjKlMnOp",
    },
  },
  NEW_RELIC: {
    name: "New Relic",
    url: {
      label: "Region",
      help: "This will select the correct environment and port via the New Relic guide.",
      options: [
        {
          label: "US - otlp.nr-data.net",
          url: "https://otlp.nr-data.net:4317",
        },
        {
          label: "EU - otlp.eu01.nr-data.net",
          url: "https://otlp.eu01.nr-data.net:4317",
        },
      ],
    },
    token: {
      label: "License key",
      help: "Generate this key in the New Relic API UI.",
      placeholder: "e.g. eu01xx1234567890abcdef1234567890abcdNRAL",
    },
  },
  SIGNOZ: {
    name: "SigNoz",
    url: {
      label: "Endpoint",
      help: "Find the endpoint for your SigNoz Cloud account.",
      placeholder: "e.g. https://ingest.us.signoz.cloud:443",
    },
    token: {
      label: "Ingestion key",
      help: "Generate this key in SigNoz Cloud settings.",
      placeholder: "e.g. 5c1b9d7a-3e2f-4a6b-8c0d-1e2f3a4b5c6d",
    },
  },
  CUSTOM: {
    name: "Custom",
    url: {
      label: "Endpoint",
      help: "Custom location where the metrics should be sent.",
      placeholder: "e.g. https://my_custom_endpoint:8000",
    },
    token: {
      label: "Token",
      help: "API key or token for the custom provider.",
      placeholder: "e.g. tok_1a2b3c4d5e6f",
    },
  },
};

/** Render's order: by name, with Custom last. */
export const METRICS_PROVIDERS: ProviderSpec[] = (
  Object.keys(SPECS) as MetricsProvider[]
)
  .map((value) => ({ value, ...SPECS[value] }))
  .sort((a, b) =>
    a.value === "CUSTOM"
      ? 1
      : b.value === "CUSTOM"
        ? -1
        : a.name.localeCompare(b.name),
  );

export function providerSpec(value: string): ProviderSpec | undefined {
  return METRICS_PROVIDERS.find((p) => p.value === value);
}

/**
 * What Render sends for the URL field: a dropdown's chosen URL, or the text
 * trimmed, with a Better Stack host given its `https://`.
 */
export function normalizeMetricsUrl(
  provider: MetricsProvider,
  raw: string,
): string {
  const url = raw.trim();
  if (
    provider === "BETTER_STACK" &&
    url.endsWith("betterstackdata.com") &&
    !/^https?:\/\//.test(url)
  ) {
    return `https://${url}`;
  }
  return url;
}

/** The i18n key of why the URL cannot be sent, or null when it can. */
export function metricsUrlError(
  provider: MetricsProvider,
  raw: string,
): string | null {
  const url = normalizeMetricsUrl(provider, raw);
  if (url === "") return "observability.metricsRequired";
  try {
    const parsed = new URL(url);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return "observability.metricsUrlInvalid";
    }
  } catch {
    return "observability.metricsUrlInvalid";
  }
  return null;
}
