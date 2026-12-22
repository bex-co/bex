import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { loadLanguageResources } from "@/i18n";
import i18n from "@/i18n/init";
import { DeleteDatabaseDialog } from "@/features/databases/components/database-confirm-dialogs";
import type { DatabaseView } from "@/features/databases/types";
import { DeleteKeyValueDialog } from "@/features/keyvalue/components/key-value-confirm-dialogs";
import type { KeyValueView } from "@/features/keyvalue/types";
import { DeleteServiceRow } from "@/features/services/components/delete-service-row";
import type { ServiceView } from "@/features/services/types";
import { adminOnlyAs } from "@/test/mocks/admin-only";

vi.mock("@tanstack/react-router", async (importOriginal) => {
  const { PlainLink } = await import("@/test/mocks/router-link");
  return {
    ...(await importOriginal<typeof import("@tanstack/react-router")>()),
    Link: PlainLink,
    useNavigate: () => vi.fn(),
  };
});
vi.mock("@/features/services/hooks/use-delete-service", () => ({
  useDeleteService: () => ({ remove: vi.fn(), deleting: false }),
}));

const useBlueprint = vi.hoisted(() => vi.fn());
vi.mock("@/features/blueprints/hooks/use-blueprint", () => ({ useBlueprint }));

const BLUEPRINT = "exs-00000000000000000001";

function deleteService(blueprintId: string | null) {
  const service = {
    id: "srv-web",
    name: "web",
    type: "web_service",
    blueprintId,
  } as ServiceView;
  return <DeleteServiceRow service={service} />;
}

beforeEach(() => {
  adminOnlyAs("admin");
  useBlueprint.mockReset();
  useBlueprint.mockReturnValue({
    blueprint: { name: "storefront" },
    loading: false,
  });
});

afterEach(async () => {
  await i18n.changeLanguage("en");
});

async function openServiceDialog(ui: ReactNode) {
  render(ui);
  await userEvent.click(screen.getByRole("button"));
  return screen.findByRole("alertdialog");
}

describe("the delete dialog's Blueprint warning (w1/294)", () => {
  it.each([
    ["en", "This resource is managed by a Blueprint"],
    ["de", "Diese Ressource wird von einem Blueprint verwaltet"],
    ["es", "Este recurso está administrado por un Blueprint"],
    ["ja", "このリソースは Blueprint により管理されています"],
    ["ko", "이 리소스는 Blueprint에서 관리됩니다"],
    ["pt", "Este recurso é gerenciado por um Blueprint"],
    ["ru", "Этот ресурс управляется через Blueprint"],
    ["zh", "此资源由 Blueprint 管理"],
  ] as const)(
    "opens a managed service's dialog in %s",
    async (language, title) => {
      i18n.addResourceBundle(
        language,
        "translation",
        await loadLanguageResources(language),
        true,
        true,
      );
      await i18n.changeLanguage(language);
      const dialog = await openServiceDialog(deleteService(BLUEPRINT));
      const warning = within(dialog).getByRole("alert");
      expect(warning).toHaveTextContent(title);
      expect(
        within(warning).getByRole("link", { name: "storefront" }),
      ).toHaveAttribute("href", `/blueprints/${BLUEPRINT}`);
      // Render's order: the warning, then what the delete does.
      expect(
        warning.compareDocumentPosition(
          within(dialog).getByText("web", { selector: "strong" }),
        ) & Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    },
  );

  it("reads Render's sentence", async () => {
    const dialog = await openServiceDialog(deleteService(BLUEPRINT));
    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "To prevent this resource from being recreated after deletion, first remove it from Blueprint storefront or disconnect the Blueprint entirely.",
    );
  });

  it("warns about nothing, and reads no Blueprint, for an unmanaged service", async () => {
    const dialog = await openServiceDialog(deleteService(null));
    expect(within(dialog).queryByRole("alert")).toBeNull();
    expect(useBlueprint).not.toHaveBeenCalled();
  });

  it("links the Blueprint by its id when its name cannot be read, and by nothing while it loads", async () => {
    useBlueprint.mockReturnValue({ blueprint: null, loading: true });
    const dialog = await openServiceDialog(deleteService(BLUEPRINT));
    expect(within(dialog).queryByRole("link")).toBeNull();
    useBlueprint.mockReturnValue({ blueprint: null, loading: false });
    await userEvent.type(within(dialog).getByRole("textbox"), "s");
    expect(
      within(dialog).getByRole("link", { name: BLUEPRINT }),
    ).toBeInTheDocument();
  });

  it.each([
    [
      "Postgres database",
      <DeleteDatabaseDialog
        key="database"
        database={{ name: "db", blueprintId: BLUEPRINT } as DatabaseView}
        open
        onOpenChange={vi.fn()}
        busy={false}
        onConfirm={vi.fn()}
      />,
    ],
    [
      "Key Value instance",
      <DeleteKeyValueDialog
        key="keyvalue"
        keyValue={{ name: "kv", blueprintId: BLUEPRINT } as KeyValueView}
        open
        onOpenChange={vi.fn()}
        busy={false}
        onConfirm={vi.fn()}
      />,
    ],
  ])("opens a managed %s's dialog too, as on Render", (_, dialog) => {
    render(dialog);
    expect(
      within(screen.getByRole("alert")).getByRole("link", {
        name: "storefront",
      }),
    ).toHaveAttribute("href", `/blueprints/${BLUEPRINT}`);
  });
});
