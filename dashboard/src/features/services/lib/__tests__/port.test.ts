import { describe, expect, it } from "vitest";
import {
  internalAddressPorts,
  openPortsDisplay,
  type PortFacts,
} from "@/features/services/lib/port";

const tcp = (...ports: number[]) =>
  ports.map((port) => ({ port, protocol: "TCP" }));

const privateService = (facts: Partial<PortFacts>): PortFacts => ({
  type: "private_service",
  port: null,
  openPorts: null,
  ...facts,
});

// w6/m148: bex-api's Service.openPorts is null (no network address), [port]
// (configured port), or the image's declared TCP ports; an image-port private
// service whose image is unread reads Render's default [10000] (w9/104).
describe("openPortsDisplay", () => {
  it("lists an image's ports in order, marking only the primary", () => {
    expect(
      openPortsDisplay(
        privateService({ port: 9000, openPorts: tcp(8123, 9000, 9009) }),
      ),
    ).toEqual({
      kind: "list",
      ports: [
        { port: 8123, primary: false },
        { port: 9000, primary: true },
        { port: 9009, primary: false },
      ],
    });
  });

  it("adds nothing beside an unread image's default address", () => {
    expect(
      openPortsDisplay(privateService({ port: 10000, openPorts: tcp(10000) })),
    ).toEqual({ kind: "none" });
    expect(
      openPortsDisplay(privateService({ port: 10000, openPorts: [] })),
    ).toEqual({
      kind: "none",
    });
  });

  it("adds nothing for a single open port that is the primary", () => {
    expect(
      openPortsDisplay(privateService({ port: 8080, openPorts: tcp(8080) })),
    ).toEqual({ kind: "none" });
  });

  // w3/m273: a configured (or native) private service also serves the
  // listeners its instances bind.
  it("lists a configured private service's runtime listeners beside its port", () => {
    expect(
      openPortsDisplay(
        privateService({ port: 5432, openPorts: tcp(5432, 9187) }),
      ),
    ).toEqual({
      kind: "list",
      ports: [
        { port: 5432, primary: true },
        { port: 9187, primary: false },
      ],
    });
  });

  it("still lists a lone port that is not the primary", () => {
    expect(
      openPortsDisplay(privateService({ port: 8080, openPorts: tcp(9000) })),
    ).toEqual({ kind: "list", ports: [{ port: 9000, primary: false }] });
  });

  it.each([
    ["a private service whose ports were not read", privateService({})],
    [
      "a web service, even one serving several ports",
      { type: "web_service", port: 3000, openPorts: tcp(3000, 9000) },
    ],
    [
      "a background worker",
      { type: "background_worker", port: null, openPorts: null },
    ],
    [
      "a fixture that predates the field",
      { type: "private_service", port: 8080 },
    ],
  ] satisfies [string, PortFacts][])("adds nothing for %s", (_name, facts) => {
    expect(openPortsDisplay(facts)).toEqual({ kind: "none" });
  });
});

// w4/835: Render's header lists a paid public service's open ports as its
// Internal Address, `<slug>:<port>` by port number, the HTTP port badged.
describe("internalAddressPorts", () => {
  const web = {
    internalAddress: "app-x1y2:3000",
    port: 3000,
    openPorts: tcp(9000, 3000),
    plan: "starter",
  };

  it("lists each open port on the address's host, by port, marking the HTTP one", () => {
    expect(internalAddressPorts(web)).toEqual([
      { address: "app-x1y2:3000", port: 3000, http: true, protocol: "TCP" },
      { address: "app-x1y2:9000", port: 9000, http: false, protocol: "TCP" },
    ]);
  });

  it.each([
    ["on Free", { ...web, plan: "free" }],
    ["with no plan, which runs as Free", { ...web, plan: null }],
    // bex-api spells an untiered App's omitted plan "" on the wire (its view
    // omits Plan for an empty tier); "" is that same runs-as-Free state.
    ["with the wire's omitted plan, which runs as Free", { ...web, plan: "" }],
    ["with no internal address", { ...web, internalAddress: null }],
    ["with no open port", { ...web, openPorts: [] }],
    ["whose ports were not read", { ...web, openPorts: null }],
    // w5/m928: the instances still run Free until the deploy that applies
    // the saved paid plan.
    [
      "while its instances run Free with a paid plan saved",
      { ...web, runningPlan: "free" },
    ],
  ])("lists none %s", (_name, facts) => {
    expect(internalAddressPorts(facts)).toEqual([]);
  });

  it("lists them while its instances run a paid plan with Free saved", () => {
    expect(
      internalAddressPorts({ ...web, plan: "free", runningPlan: "starter" }),
    ).toHaveLength(2);
  });
});
