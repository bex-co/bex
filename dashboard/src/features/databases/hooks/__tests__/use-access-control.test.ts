import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, act } from "@testing-library/react";
import { CombinedGraphQLErrors } from "@apollo/client/errors";

const createCredentialMut = vi.fn();
const writeQuery = vi.fn();
let queryState: { data?: unknown; loading?: boolean } = {};
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({ cache: { writeQuery } }),
  useQuery: () => ({ data: undefined, ...queryState, refetch: vi.fn() }),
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

describe("useDatabaseCredentials createCredential", () => {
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
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1", false));
    let created: boolean | undefined;
    await act(async () => {
      created = await result.current.createCredential("pg_monitor");
    });
    expect(created).toBe(false);
    expect(toastError).toHaveBeenCalledWith(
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
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1", false));
    await act(async () => {
      await result.current.createCredential(name);
    });
    expect(toastError).toHaveBeenCalledWith(message);
  });

  // w5/m265: Render's create sends `username` and echoes no password.
  it("sends Render's username and stores the answered list", async () => {
    const list = [
      { __typename: "DatabaseCredential", username: "rotated", default: true },
    ];
    createCredentialMut.mockResolvedValue({
      data: { createDatabaseCredential: list },
    });
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1", false));
    let created: boolean | undefined;
    await act(async () => {
      created = await result.current.createCredential("rotated");
    });
    expect(created).toBe(true);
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

  // w34-routine/598: a suspended database applies the new default only after a
  // resume, and its connection info reads the previous one until then.
  it.each([
    [
      false,
      "rotated is now the default credential. Its password is in the connection info.",
    ],
    [
      true,
      "rotated is now the default credential. Connection info switches to it once you resume the database.",
    ],
  ])(
    "says when the new default applies (suspended: %s)",
    async (suspended, message) => {
      createCredentialMut.mockResolvedValue({ data: {} });
      const { result } = renderHook(() =>
        useDatabaseCredentials("dpg-1", suspended),
      );
      await act(async () => {
        await result.current.createCredential("rotated");
      });
      expect(toastSuccess).toHaveBeenCalledExactlyOnceWith(message);
    },
  );

  // w34-routine/598: the way out of a refused delete is the server's sentence.
  it("shows why a delete waits for a resume", async () => {
    createCredentialMut.mockRejectedValue(
      uncodedGraphQLError(
        'conflict: Postgres "dpg-1" is suspended; resume it so its new default credential applies, then delete this one',
      ),
    );
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1", true));
    await act(async () => {
      expect(await result.current.deleteCredential("old_cred")).toBe(false);
    });
    expect(toastError).toHaveBeenCalledWith(
      'Postgres "dpg-1" is suspended; resume it so its new default credential applies, then delete this one',
    );
  });

  it("keeps the server's reason for any other refusal", async () => {
    createCredentialMut.mockRejectedValue(
      uncodedGraphQLError('bad request: user "analytics" already exists'),
    );
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1", false));
    await act(async () => {
      await result.current.createCredential("analytics");
    });
    expect(toastError).toHaveBeenCalledWith('User "analytics" already exists');
  });

  // w5/166: the browser's "Failed to fetch" is untranslated and names
  // nothing the user can act on, so the toast reads the copy alone.
  it("shows reason-less copy for a transport failure, in the user's language", async () => {
    createCredentialMut.mockRejectedValue(new TypeError("Failed to fetch"));
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1", false));
    await act(async () => {
      await result.current.createCredential("analytics");
    });
    expect(toastError).toHaveBeenLastCalledWith(
      "Couldn't create the credential. Please try again.",
    );

    await i18n.changeLanguage("zh");
    try {
      const zh = renderHook(() => useDatabaseCredentials("dpg-1", false));
      await act(async () => {
        await zh.result.current.createCredential("analytics");
      });
      expect(toastError).toHaveBeenLastCalledWith("无法创建凭据，请重试。");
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
    const { result } = renderHook(() => useDatabaseCredentials("dpg-1", false));
    await act(async () => {
      expect(await result.current.createCredential("rotated")).toBe(false);
    });
    expect(toastError).toHaveBeenLastCalledWith(
      "This action is limited to admins.",
    );

    await i18n.changeLanguage("zh");
    try {
      const zh = renderHook(() => useDatabaseCredentials("dpg-1", false));
      await act(async () => {
        expect(await zh.result.current.deleteCredential("old_cred")).toBe(
          false,
        );
      });
      expect(toastError).toHaveBeenLastCalledWith("此操作仅限管理员执行。");
    } finally {
      await i18n.changeLanguage("en");
    }
  });
});
