import { describe, expect, it } from "vitest";
import { SavedSearchType } from "@/graphql/definitions";
import {
  VIEW_FIELDS,
  VIEW_FIELDS_BY_TYPE,
  documentFromRows,
  freeViewName,
  instanceChoiceLabel,
  newFilterRow,
  openingRows,
  rowsFromDocument,
  viewFieldIsSingle,
  viewFieldLogLabel,
  viewFieldOperators,
  viewFieldOptions,
  viewLogType,
  viewRangePresets,
  viewValueKind,
  withField,
} from "../view-filters";

// The Edit view modal's model of Render's filter document (w3/m507): what it
// reads from a stored view, what it saves, and the rules it shares with
// bex-api's internal/savedsearch validator.

describe("the view filter document", () => {
  it("round-trips a stored document through the editor's rows", () => {
    const doc = {
      filters: [
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-1"] },
        { field: "RESOURCE_TYPE", operator: "IS_NOT", values: ["postgres"] },
        { field: "LEVEL", operator: "IS_NOT", values: ["info", "debug"] },
      ],
      version: 1,
    };
    const rows = rowsFromDocument(doc, SavedSearchType.ApplicationLogs);
    expect(rows[2]).toMatchObject({ field: "LEVEL", operator: "IS_NOT" });
    expect(rows.map((row) => row.field)).toEqual([
      "ENVIRONMENT",
      "RESOURCE_TYPE",
      "LEVEL",
    ]);
    expect(new Set(rows.map((row) => row.key)).size).toBe(3);
    expect(documentFromRows(rows, SavedSearchType.ApplicationLogs)).toEqual(
      doc,
    );
  });

  it("offers Render's Resource Types and reads bex's earlier ones as Render's (w2/088)", () => {
    expect(viewFieldOptions("RESOURCE_TYPE").map((o) => o.value)).toEqual([
      "server",
      "cron_job",
      "postgres",
      "redis",
    ]);
    for (const type of [
      SavedSearchType.ApplicationLogs,
      SavedSearchType.Metrics,
    ]) {
      const stored = {
        filters: [
          {
            field: "RESOURCE_TYPE",
            operator: "IS",
            values: ["SERVICE", "CRON_JOB", "postgres", "KEY_VALUE", "worker"],
          },
        ],
        version: 1,
      };
      const rows = rowsFromDocument(stored, type);
      expect(rows[0].values).toEqual([
        "server",
        "cron_job",
        "postgres",
        "redis",
        "worker",
      ]);
      expect(documentFromRows(rows, type).filters).toEqual([
        {
          field: "RESOURCE_TYPE",
          operator: "IS",
          values: ["server", "cron_job", "postgres", "redis", "worker"],
        },
      ]);
    }
    // Only Resource Type's values are types.
    expect(
      rowsFromDocument(
        {
          filters: [{ field: "LEVEL", operator: "IS", values: ["SERVICE"] }],
          version: 1,
        },
        SavedSearchType.ApplicationLogs,
      )[0].values,
    ).toEqual(["SERVICE"]);
  });

  it("reads and saves Render's document, its range and display (w3/083)", () => {
    const doc = {
      filters: [
        { field: "LEVEL", operator: "IS", values: ["error"] },
        { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeout"] },
      ],
      version: 1,
      timeRange: { relative: "4h" },
      display: { aggregationMethod: "AVG", requestGroupBy: "STATUS_CODE" },
    };
    const rows = rowsFromDocument(doc, SavedSearchType.ApplicationLogs);
    expect(
      rows.map(({ field, operator, values }) => [field, operator, values]),
    ).toEqual([
      ["LEVEL", "IS", ["error"]],
      ["TEXT_SEARCH", "CONTAINS", ["timeout"]],
      ["TIME_RANGE", "IS", ["4h"]],
    ]);
    expect(
      documentFromRows(rows, SavedSearchType.ApplicationLogs, doc),
    ).toEqual(doc);
    // A view with no range saves none, and a new view has no display.
    expect(
      documentFromRows(rows.slice(0, 1), SavedSearchType.ApplicationLogs),
    ).toEqual({
      filters: [{ field: "LEVEL", operator: "IS", values: ["error"] }],
      version: 1,
    });
  });

  it("drops a row left with no value when it saves, as Render's Done does (w2/090)", () => {
    const type = SavedSearchType.ApplicationLogs;
    const rows = [
      { key: "a", field: "ENVIRONMENT", operator: "IS", values: [] },
      { key: "b", field: "LEVEL", operator: "IS_NOT", values: ["debug"] },
      { key: "c", field: "TEXT_SEARCH", operator: "CONTAINS", values: [] },
      { key: "d", field: "TIME_RANGE", operator: "IS", values: [] },
    ] as const;
    expect(
      documentFromRows(
        rows.map((row) => ({ ...row, values: [...row.values] })),
        type,
      ),
    ).toEqual({
      filters: [{ field: "LEVEL", operator: "IS_NOT", values: ["debug"] }],
      version: 1,
    });
  });

  it("opens on one empty row of the type's first field when no row is left, and leaves out a gone environment (w2/090)", () => {
    // Render's modal: `n.slice(0,1)` of the type's fields, no value.
    for (const [type, field, operator] of [
      [SavedSearchType.ApplicationLogs, "ENVIRONMENT", "IS"],
      [SavedSearchType.RequestLogs, "ENVIRONMENT", "IS"],
      [SavedSearchType.Metrics, "RESOURCE_TYPE", "IS"],
    ] as const) {
      expect(openingRows([], type, ["evm-1"])).toEqual([
        { key: expect.any(String), field, operator, values: [] },
      ]);
    }
    const type = SavedSearchType.ApplicationLogs;
    const stored = rowsFromDocument(
      {
        version: 1,
        filters: [
          { field: "ENVIRONMENT", operator: "IS", values: ["evm-gone"] },
          { field: "LEVEL", operator: "IS", values: ["error"] },
        ],
      },
      type,
    );
    // An environment the project no longer has is not listed, so its row is
    // left out; the others open as stored.
    expect(
      openingRows(stored, type, ["evm-1"]).map((row) => row.field),
    ).toEqual(["LEVEL"]);
    expect(openingRows(stored, type, ["evm-1", "evm-gone"])).toEqual(stored);
    // Unread environments leave the row as stored.
    expect(openingRows(stored, type, undefined)).toEqual(stored);
    // Nothing left: the empty first row.
    expect(openingRows(stored.slice(0, 1), type, [])).toEqual([
      {
        key: expect.any(String),
        field: "ENVIRONMENT",
        operator: "IS",
        values: [],
      },
    ]);
  });

  // Render's ProjectLogs chunk gives a log view the log ranges with no plan
  // gate (`!e.ownerTiers`), so not Last 14 days or Last 30 days (w2/097).
  it("gives a log view's Time Range Render's five ranges and a metrics view Metrics' ladder", () => {
    for (const type of [
      SavedSearchType.ApplicationLogs,
      SavedSearchType.RequestLogs,
    ]) {
      expect(viewRangePresets(type).map((preset) => preset.id)).toEqual([
        "1h",
        "4h",
        "24h",
        "2d",
        "7d",
      ]);
    }
    expect(
      viewRangePresets(SavedSearchType.Metrics).map((preset) => preset.id),
    ).toEqual(["30m", "1h", "4h", "12h", "24h", "2d", "7d", "14d", "30d"]);
  });

  it("leaves out a range the view type's Time Range does not list (w2/090, w2/097)", () => {
    const doc = (relative: string) => ({
      version: 1,
      filters: [],
      timeRange: { relative },
    });
    // A log view's five have no 30m, 12h, 14d or 30d; Metrics' ladder has
    // them all.
    for (const range of ["30m", "12h", "14d", "30d", "90d"]) {
      expect(rowsFromDocument(doc(range), SavedSearchType.RequestLogs)).toEqual(
        [],
      );
    }
    expect(
      rowsFromDocument(doc("7d"), SavedSearchType.ApplicationLogs).map(
        (row) => row.values,
      ),
    ).toEqual([["7d"]]);
    for (const range of ["12h", "14d"]) {
      expect(
        rowsFromDocument(doc(range), SavedSearchType.Metrics).map(
          (row) => row.values,
        ),
      ).toEqual([[range]]);
    }
  });

  it("reads bex's earlier document and saves it in Render's shape", () => {
    const rows = rowsFromDocument(
      {
        filters: [
          { field: "TIME_RANGE", operator: "IS", values: ["7d"] },
          { field: "TEXT", operator: "IS", values: ["timeout"] },
        ],
        version: 1,
      },
      SavedSearchType.ApplicationLogs,
    );
    expect(
      rows.map(({ field, operator, values }) => [field, operator, values]),
    ).toEqual([
      ["TEXT_SEARCH", "CONTAINS", ["timeout"]],
      ["TIME_RANGE", "IS", ["7d"]],
    ]);
    expect(documentFromRows(rows, SavedSearchType.ApplicationLogs)).toEqual({
      filters: [
        { field: "TEXT_SEARCH", operator: "CONTAINS", values: ["timeout"] },
      ],
      version: 1,
      timeRange: { relative: "7d" },
    });
  });

  it("keeps only what this view type's editor can show", () => {
    const rows = rowsFromDocument(
      {
        filters: [
          { field: "METHOD", operator: "IS", values: ["GET"] },
          { field: "LEVEL", operator: "MATCHES", values: ["error"] },
          { field: "LEVEL", operator: "CONTAINS", values: ["error"] },
          { field: "BOGUS", operator: "IS", values: ["x"] },
          { field: "TEXT_SEARCH", operator: "IS", values: ["x"] },
          {
            field: "TEXT_SEARCH",
            operator: "CONTAINS",
            values: ["timeout", 7],
          },
          "not a filter",
        ],
        version: 1,
        timeRange: { relative: 4 },
      },
      SavedSearchType.ApplicationLogs,
    );
    expect(rows).toEqual([
      {
        key: expect.any(String),
        field: "TEXT_SEARCH",
        operator: "CONTAINS",
        values: ["timeout"],
      },
    ]);
    expect(rowsFromDocument(undefined, SavedSearchType.RequestLogs)).toEqual(
      [],
    );
    expect(
      rowsFromDocument({ filters: "no" }, SavedSearchType.RequestLogs),
    ).toEqual([]);
  });

  it("edits a Service Metrics view's five fields, its display options as rows (w2/m854)", () => {
    const type = SavedSearchType.Metrics;
    const doc = {
      version: 1,
      filters: [
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-1"] },
        { field: "RESOURCE_TYPE", operator: "IS", values: ["postgres"] },
        // bex's Edit view offered these until w2/m854; Render's offers
        // neither, so the editor drops them.
        { field: "RESOURCE", operator: "IS", values: ["srv-1"] },
        { field: "RESOURCE_TYPE", operator: "IS_NOT", values: ["server"] },
      ],
      timeRange: { relative: "7d" },
      display: {
        requestGroupBy: "STATUS_CODE",
        aggregationMethod: "MAX",
        rootTasksOnly: true,
      },
    };
    const rows = rowsFromDocument(doc, type);
    // In Render's field order, whatever the document's.
    expect(
      rows.map(({ field, operator, values }) => [field, operator, values]),
    ).toEqual([
      ["RESOURCE_TYPE", "IS", ["postgres"]],
      ["ENVIRONMENT", "IS", ["evm-1"]],
      ["TIME_RANGE", "IS", ["7d"]],
      ["AGGREGATION_METHOD", "IS", ["MAX"]],
      ["REQUEST_GROUP_BY", "IS", ["STATUS_CODE"]],
    ]);
    // Saved back: each row in its place, other display options kept.
    expect(documentFromRows(rows, type, doc)).toEqual({
      version: 1,
      filters: [
        { field: "RESOURCE_TYPE", operator: "IS", values: ["postgres"] },
        { field: "ENVIRONMENT", operator: "IS", values: ["evm-1"] },
      ],
      timeRange: { relative: "7d" },
      display: {
        aggregationMethod: "MAX",
        requestGroupBy: "STATUS_CODE",
        rootTasksOnly: true,
      },
    });
    // A display row removed leaves its option out; none left, no display.
    expect(
      documentFromRows(
        rows.filter((row) => row.field !== "AGGREGATION_METHOD"),
        type,
        doc,
      ).display,
    ).toEqual({ requestGroupBy: "STATUS_CODE", rootTasksOnly: true });
    expect(
      documentFromRows(rows.slice(0, 3), type, {
        display: { aggregationMethod: "MAX" },
      }),
    ).not.toHaveProperty("display");
    // A log view keeps every display option as written.
    expect(
      documentFromRows([], SavedSearchType.ApplicationLogs, doc).display,
    ).toEqual(doc.display);
  });

  it("shows a display option only for a value its row offers", () => {
    const rows = rowsFromDocument(
      {
        version: 1,
        filters: [],
        display: { aggregationMethod: "QUANTILE", requestGroupBy: "NONE" },
      },
      SavedSearchType.Metrics,
    );
    expect(rows).toEqual([]);
    // A log view has no display rows.
    expect(
      rowsFromDocument(
        { version: 1, display: { aggregationMethod: "MAX" } },
        SavedSearchType.ApplicationLogs,
      ),
    ).toEqual([]);
  });

  it("offers the capture's fields per type, in Render's order", () => {
    expect(VIEW_FIELDS_BY_TYPE[SavedSearchType.ApplicationLogs]).toEqual([
      "ENVIRONMENT",
      "RESOURCE",
      "RESOURCE_TYPE",
      "LEVEL",
      "INSTANCE",
      "TEXT_SEARCH",
      "TIME_RANGE",
    ]);
    expect(VIEW_FIELDS_BY_TYPE[SavedSearchType.RequestLogs]).toEqual([
      "ENVIRONMENT",
      "RESOURCE",
      "RESOURCE_TYPE",
      "LEVEL",
      "INSTANCE",
      "METHOD",
      "STATUS_CODE",
      "HOST",
      "PATH",
      "TIME_RANGE",
    ]);
    expect(VIEW_FIELDS_BY_TYPE[SavedSearchType.Metrics]).toEqual([
      "RESOURCE_TYPE",
      "ENVIRONMENT",
      "TIME_RANGE",
      "AGGREGATION_METHOD",
      "REQUEST_GROUP_BY",
    ]);
  });

  it("negates every field Render's editor negates", () => {
    // Render's Edit view: `is one of` / `is not one of` on the scope fields
    // and the line fields, `is` on Environment and Time Range, and
    // `contains` on Text Search (w3/m523, w3/083).
    for (const field of [
      "RESOURCE",
      "RESOURCE_TYPE",
      "LEVEL",
      "INSTANCE",
      "METHOD",
      "STATUS_CODE",
      "HOST",
      "PATH",
    ] as const) {
      expect(viewFieldOperators(field, SavedSearchType.RequestLogs)).toEqual([
        "IS",
        "IS_NOT",
      ]);
    }
    for (const field of [
      "ENVIRONMENT",
      "TIME_RANGE",
      "AGGREGATION_METHOD",
      "REQUEST_GROUP_BY",
    ] as const) {
      expect(viewFieldOperators(field, SavedSearchType.Metrics)).toEqual([
        "IS",
      ]);
      expect(viewFieldIsSingle(field)).toBe(true);
    }
    expect(
      viewFieldOperators("TEXT_SEARCH", SavedSearchType.ApplicationLogs),
    ).toEqual(["CONTAINS"]);
    // A metrics view's Resource Type is `is one of` alone, as Render's
    // (w2/m854); a log view's negates.
    expect(
      viewFieldOperators("RESOURCE_TYPE", SavedSearchType.Metrics),
    ).toEqual(["IS"]);
    expect(
      viewFieldOperators("RESOURCE_TYPE", SavedSearchType.ApplicationLogs),
    ).toEqual(["IS", "IS_NOT"]);
    expect(viewFieldIsSingle("RESOURCE")).toBe(false);
  });

  it("adds a row on the first unused field, and none once every field is used", () => {
    const type = SavedSearchType.ApplicationLogs;
    const rows = [newFilterRow(type, [])!];
    expect(rows[0]).toMatchObject({
      field: "ENVIRONMENT",
      operator: "IS",
      values: [],
    });
    while (true) {
      const next = newFilterRow(type, rows);
      if (!next) break;
      rows.push(next);
    }
    expect(rows.map((row) => row.field)).toEqual(VIEW_FIELDS_BY_TYPE[type]);

    const moved = withField(
      { ...rows[1], operator: "IS_NOT", values: ["srv-1"] },
      "LEVEL",
      type,
    );
    expect(moved).toMatchObject({ field: "LEVEL", operator: "IS", values: [] });
    expect(moved.key).toBe(rows[1].key);
  });

  it("picks every line field from the project's logs and names an instance by its resource (w3/079, w3/084)", () => {
    // Render's editor lists logValues for each line field; only Text Search
    // is typed.
    expect(
      Object.fromEntries(
        VIEW_FIELDS.map((field) => [
          field,
          [viewValueKind(field), viewFieldLogLabel(field)],
        ]),
      ),
    ).toEqual({
      ENVIRONMENT: ["environment", undefined],
      RESOURCE: ["resource", undefined],
      RESOURCE_TYPE: ["options", undefined],
      LEVEL: ["discovered", "level"],
      INSTANCE: ["discovered", "instance"],
      TEXT_SEARCH: ["text", undefined],
      METHOD: ["discovered", "method"],
      STATUS_CODE: ["discovered", "statusCode"],
      HOST: ["discovered", "host"],
      PATH: ["discovered", "path"],
      TIME_RANGE: ["timeRange", undefined],
      AGGREGATION_METHOD: ["choice", undefined],
      REQUEST_GROUP_BY: ["choice", undefined],
    });
    expect(viewLogType(SavedSearchType.ApplicationLogs)).toBe("app");
    expect(viewLogType(SavedSearchType.RequestLogs)).toBe("request");

    const resources = [
      { value: "srv-web", label: "storefront" },
      { value: "srv-web2", label: "storefront-2" },
    ];
    expect(instanceChoiceLabel("srv-web-0123456789abcdefghij", resources)).toBe(
      "storefront · 01234",
    );
    // srv-web's id begins srv-web2's, but only the whole id and its dash
    // name an instance's resource.
    expect(
      instanceChoiceLabel("srv-web2-0123456789abcdefghij", resources),
    ).toBe("storefront-2 · 01234");
    expect(
      instanceChoiceLabel("srv-gone-0123456789abcdefghij", resources),
    ).toBe("srv-gone-0123456789abcdefghij");
  });

  it("numbers a new view's name when the project already has it", () => {
    expect(freeViewName("Request Logs", ["Application Logs"])).toBe(
      "Request Logs",
    );
    expect(
      freeViewName("Application Logs", [
        "Application Logs",
        "Application Logs 2",
      ]),
    ).toBe("Application Logs 3");
  });
});
