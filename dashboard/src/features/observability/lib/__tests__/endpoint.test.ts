import { describe, expect, it } from "vitest";
import { logEndpointError } from "@/features/observability/lib/endpoint";

describe("logEndpointError", () => {
  it.each([
    "logs.papertrailapp.com:34302",
    "localhost:514",
    "https://logs.example.com/ingest",
    "http://10.0.0.1:8080",
    "  logs.example.com:6514  ",
  ])("takes %s", (value) => {
    expect(logEndpointError(value)).toBeNull();
  });

  it.each([
    "logs.example.com",
    "logs.example.com:",
    "ftp://logs.example.com",
    "https://",
    "host name:80",
    "-bad-.example.com:1",
  ])("refuses %s with Render's message", (value) => {
    expect(logEndpointError(value)).toBe("observability.endpointInvalid");
  });

  it("leaves a blank field to the form's required check", () => {
    expect(logEndpointError("")).toBeNull();
    expect(logEndpointError("   ")).toBeNull();
  });
});
