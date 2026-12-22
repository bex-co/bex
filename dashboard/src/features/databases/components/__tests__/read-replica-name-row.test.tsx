import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MockedProvider } from "@apollo/client/testing/react";
import type { MockLink } from "@apollo/client/testing";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  DatabaseDocument,
  RenameDatabaseDocument,
} from "@/graphql/definitions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import { DatabaseNameRow } from "@/features/databases/components/database-name-row";
import type { DatabaseDetailView } from "@/features/databases/types";

// w6/m1160: a read replica's Name is Render's for a replica, "A unique name
// for your database.", edited with the permission a primary's needs, renamed
// by the replica's own id, and its Postgres re-read, whose Read Replicas
// field lists it by name. The real rename hook runs against mocked bex-api.

const toastSuccess = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());
vi.mock("sonner", () => ({
  toast: { success: toastSuccess, error: toastError },
}));

const PRIMARY = "dpg-orders";
const REPLICA = `${PRIMARY}-ro-reports`;

const replica: DatabaseDetailView = {
  id: REPLICA,
  primaryPostgresId: PRIMARY,
  name: "reports",
  status: "available",
  plan: "basic-1gb",
  version: "16",
  diskSizeGB: 16,
  diskAutoscalingEnabled: false,
  poolerEnabled: false,
  createdAt: null,
  public: false,
  suspended: "not_suspended",
  databaseName: "orders",
  databaseUser: "orders_user",
  highAvailabilityEnabled: false,
  readReplicas: [],
  externalHost: null,
  backupsEnabled: true,
  dataCenter: null,
};

const renamed = vi.fn(() => ({
  data: {
    renameDatabase: {
      __typename: "Database" as const,
      id: REPLICA,
      name: "analytics",
      databaseName: "orders",
      databaseUser: "orders_user",
      externalHost: null,
    },
  },
}));
const taken = vi.fn(() => ({
  errors: [
    {
      message:
        'a read replica named "analytics" already exists on this Postgres',
      extensions: { code: 409, errorCode: "CONFLICT" },
    },
  ],
}));
// The Postgres's own read, which the rename re-reads.
const primaryRead = vi.fn(() => ({ data: { database: null } }));

function renderRow(rename: typeof renamed | typeof taken, onRenamed = vi.fn()) {
  const mocks: MockLink.MockedResponse[] = [
    {
      request: {
        query: RenameDatabaseDocument,
        variables: { id: REPLICA, name: "analytics" },
      },
      result: rename as never,
    },
    {
      request: { query: DatabaseDocument, variables: { id: PRIMARY } },
      result: primaryRead,
    },
  ];
  render(
    <MockedProvider mocks={mocks}>
      <DatabaseNameRow database={replica} onRenamed={onRenamed} />
    </MockedProvider>,
  );
  return onRenamed;
}

async function saveName(name: string) {
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Edit database name" }));
  const input = screen.getByLabelText("Name");
  await user.clear(input);
  await user.type(input, name);
  await user.click(screen.getByRole("button", { name: "Save changes" }));
  return { user, input };
}

beforeEach(() => {
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  renamed.mockClear();
  taken.mockClear();
  primaryRead.mockClear();
  toastSuccess.mockReset();
  toastError.mockReset();
});

describe("a read replica's Name (w6/m1160)", () => {
  it("is editable with update permission, under Render's helper", () => {
    renderRow(renamed);

    expect(screen.getByText("A unique name for your database.")).toBeVisible();
    expect(screen.getByLabelText("Name")).toHaveValue("reports");
    expect(
      screen.getByRole("button", { name: "Edit database name" }),
    ).toBeVisible();
  });

  it("is read-only without it, as a primary's is", () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    renderRow(renamed);

    expect(screen.getByLabelText("Name")).toBeDisabled();
    expect(
      screen.queryByRole("button", { name: "Edit database name" }),
    ).toBeNull();
    expect(screen.getByText(CREATE_REASON)).toBeVisible();
  });

  it("saves by the replica's id and re-reads its Postgres", async () => {
    const onRenamed = renderRow(renamed);

    await saveName("analytics");

    await waitFor(() => expect(onRenamed).toHaveBeenCalledOnce());
    expect(renamed).toHaveBeenCalledOnce();
    await waitFor(() => expect(primaryRead).toHaveBeenCalledOnce());
    expect(toastSuccess).toHaveBeenCalledWith("Renamed database to analytics.");
    expect(toastError).not.toHaveBeenCalled();
  });

  it("says a taken name under the field, until it is edited", async () => {
    const onRenamed = renderRow(taken);

    const { user, input } = await saveName("analytics");

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "A read replica with that name already exists on this Postgres.",
    );
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(taken).toHaveBeenCalledOnce();
    expect(toastError).not.toHaveBeenCalled();
    expect(onRenamed).not.toHaveBeenCalled();
    expect(primaryRead).not.toHaveBeenCalled();

    await user.type(input, "-2");
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
