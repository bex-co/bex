import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";

const createCredentialMut = vi.fn();
const writeQuery = vi.fn();
let queryState: { data?: unknown; loading?: boolean } = {};
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ cache: { writeQuery } }),
  useQuery: () => ({
    data: undefined,
    ...queryState,
    refetch: vi.fn().mockResolvedValue({}),
  }),
  useMutation: () => [createCredentialMut, { loading: false }],
}));

const toastError = vi.fn();
const toastSuccess = vi.fn();
vi.mock("sonner", () => ({
  toast: {
    success: (...a: unknown[]) => toastSuccess(...a),
    error: (...a: unknown[]) => toastError(...a),
  },
}));

import i18n from "@/i18n/init";
import { UNTIL_DISMISSED } from "@/common/lib/outcome-unknown-toast";
import { uncodedGraphQLError } from "@/test/mocks/apollo";
import {
  useDatabaseAllowList,
  useDatabaseCredentials,
} from "@/features/databases/hooks/use-access-control";

beforeEach(() => {
  createCredentialMut.mockReset();
  toastError.mockReset();
  toastSuccess.mockReset();
  queryState = {};
});

// w4/m315: an allowlist still loading is unknown, not empty, so the card
// previews rows instead of saying the database has no rules.
describe("useDatabaseAllowList allowListPending", () => {
  it("is pending only while the first allowlist read is in flight", () => {
    queryState = { loading: true };
    expect(
      renderHook(() => useDatabaseAllowList("dpg-1")).result.current
        .allowListPending,
    ).toBe(true);

    queryState = {
      loading: true,
      data: { database: { id: "dpg-1", public: true, ipAllowListEntries: [] } },
    };
    expect(
      renderHook(() => useDatabaseAllowList("dpg-1")).result.current
        .allowListPending,
    ).toBe(false);

    queryState = { loading: false };
    const { result } = renderHook(() => useDatabaseAllowList("dpg-1"));
    expect(result.current.allowListPending).toBe(false);
    expect(result.current.allowList).toBeNull();
  });
});

// w6/448: a credentials list nobody could read is unknown, not empty.
describe("useDatabaseCredentials credentialsUnread", () => {
  it.each([
    ["a first read in flight", { loading: true }, true, false],
    ["a first read that failed", { loading: false }, false, true],
    [
      "a list that was read",
      { loading: false, data: { databaseCredentials: [] } },
      false,
      false,
    ],
    [
      "a poll over a list that was read",
      { loading: true, data: { databaseCredentials: [] } },
      false,
      false,
    ],
  ])("tells %s", (_, state, pending, unread) => {
    queryState = state;
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1"));
    expect(result.current.credentialsPending).toBe(pending);
    expect(result.current.credentialsUnread).toBe(unread);
  });
});

describe("useDatabaseCredentials createCredential", () => {
  // w6/446: a failed create is the dialog's to say, so it answers the refusal
  // and toasts nothing.
  async function refusalOf(name: string): Promise<string | null | undefined> {
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1"));
    let refusal: string | null | undefined;
    await act(async () => {
      refusal = await result.current.createCredential(name);
    });
    expect(toastError).not.toHaveBeenCalled();
    expect(toastSuccess).not.toHaveBeenCalled();
    return refusal;
  }

  // w5/m118: add-credential refusals are coded; a role PostgreSQL owns is worded
  // locally from its code rather than echoing the server's English.
  it("words a reserved role from POSTGRES_IDENTIFIER_RESERVED", async () => {
    createCredentialMut.mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message:
              'name "pg_monitor" is reserved by PostgreSQL; choose another name',
            extensions: { code: "POSTGRES_IDENTIFIER_RESERVED", field: "name" },
          },
        ],
      }),
    );
    expect(await refusalOf("pg_monitor")).toBe(
      "“pg_monitor” is reserved by PostgreSQL. Choose another name.",
    );
  });

  // w6/290: a name PostgreSQL does not own is worded for whoever does.
  it.each([
    [
      "datadog",
      "“datadog” is reserved for Datadog monitoring. Choose another name.",
    ],
    ["render", "“render” is reserved by the platform. Choose another name."],
    [
      "primaryuser",
      "“primaryuser” is reserved by the platform. Choose another name.",
    ],
  ])("words a refused %s for whoever reserves it", async (name, message) => {
    createCredentialMut.mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message: "username is reserved; choose another name",
            extensions: {
              code: "POSTGRES_IDENTIFIER_RESERVED",
              field: "username",
            },
          },
        ],
      }),
    );
    expect(await refusalOf(name)).toBe(message);
  });

  // w5/m265: Render's create sends `username` and echoes no password.
  it("sends Render's username and stores the answered list", async () => {
    const list = [
      { __typename: "DatabaseCredential", username: "rotated", default: true },
    ];
    createCredentialMut.mockResolvedValue({
      data: { createDatabaseCredential: list },
    });
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1"));
    let refusal: string | null | undefined;
    await act(async () => {
      refusal = await result.current.createCredential("rotated");
    });
    expect(refusal).toBeNull();
    expect(createCredentialMut).toHaveBeenCalledWith({
      variables: { id: "dpg-1", username: "rotated" },
    });
    expect(writeQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        variables: { id: "dpg-1" },
        data: { databaseCredentials: list },
      }),
    );
  });

  // w6/446: as on Render, the new row is the confirmation.
  it("toasts nothing for a create", async () => {
    createCredentialMut.mockResolvedValue({ data: {} });
    expect(await refusalOf("rotated")).toBeNull();
  });

  it("keeps the server's reason for any other refusal", async () => {
    createCredentialMut.mockRejectedValue(
      uncodedGraphQLError('bad request: user "analytics" already exists'),
    );
    expect(await refusalOf("analytics")).toBe(
      'User "analytics" already exists',
    );
  });

  // w5/166: the browser's "Failed to fetch" is untranslated and names
  // nothing the user can act on, so the dialog reads Render's copy alone.
  it("answers Render's sentence for a transport failure, in the user's language", async () => {
    createCredentialMut.mockRejectedValue(new TypeError("Failed to fetch"));
    expect(await refusalOf("analytics")).toBe(
      "We weren't able to create this credential. Refresh and try again?",
    );

    await i18n.changeLanguage("zh");
    try {
      expect(await refusalOf("analytics")).toBe(
        "无法创建此凭据。要刷新后重试吗？",
      );
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  // w5/m1056: a raced protected-environment refusal on credential mutations
  // reads Render's localized "This action is limited to admins." copy.
  it("words a protected-environment refusal as admin-only in the user's language", async () => {
    createCredentialMut.mockRejectedValue(
      new CombinedGraphQLErrors({
        data: null,
        errors: [
          {
            message: "only workspace Admins can manage credentials",
            extensions: { code: "PROTECTED_ENVIRONMENT_ADMIN_REQUIRED" },
          },
        ],
      }),
    );
    expect(await refusalOf("rotated")).toBe(
      "This action is limited to admins.",
    );

    await i18n.changeLanguage("zh");
    try {
      await deleteOldCredential();
      expect(toastError).toHaveBeenLastCalledWith(
        "此操作仅限管理员执行。",
        UNTIL_DISMISSED,
      );
    } finally {
      await i18n.changeLanguage("en");
    }
  });
});

async function deleteOldCredential(): Promise<void> {
  const { result } = renderHook(() => useDatabaseCredentials("dpg-1"));
  await act(() => result.current.deleteCredential("old_cred"));
}

describe("useDatabaseCredentials deleteCredential", () => {
  it("stores the answered list and says the revocation was requested", async () => {
    const list = [
      { __typename: "DatabaseCredential", username: "rotated", default: true },
    ];
    createCredentialMut.mockResolvedValue({
      data: { deleteDatabaseCredential: list },
    });
    await deleteOldCredential();

    expect(createCredentialMut).toHaveBeenCalledWith({
      variables: { id: "dpg-1", username: "old_cred" },
    });
    expect(writeQuery).toHaveBeenLastCalledWith(
      expect.objectContaining({
        variables: { id: "dpg-1" },
        data: { databaseCredentials: list },
      }),
    );
    expect(toastSuccess).toHaveBeenCalledExactlyOnceWith(
      "Revocation requested for old_cred.",
    );
    expect(toastError).not.toHaveBeenCalled();
  });

  // w34-routine/598: the way out of a refused delete is the server's sentence.
  it("shows why a delete waits for a resume", async () => {
    createCredentialMut.mockRejectedValue(
      uncodedGraphQLError(
        'conflict: Postgres "dpg-1" is suspended; resume it so its new default credential applies, then delete this one',
      ),
    );
    await deleteOldCredential();
    expect(toastError).toHaveBeenCalledExactlyOnceWith(
      'Postgres "dpg-1" is suspended; resume it so its new default credential applies, then delete this one',
      UNTIL_DISMISSED,
    );
    expect(toastSuccess).not.toHaveBeenCalled();
  });

  // w6/447: Render's failure, which stays until dismissed.
  it("says Render's sentence for a transport failure", async () => {
    createCredentialMut.mockRejectedValue(new TypeError("Failed to fetch"));
    await deleteOldCredential();
    expect(toastError).toHaveBeenCalledExactlyOnceWith(
      "We weren't able to delete this credential old_cred. Refresh and try again?",
      UNTIL_DISMISSED,
    );
  });
});
