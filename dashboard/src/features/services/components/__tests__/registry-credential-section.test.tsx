import { useState } from "react";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { RegistryCredentialRow } from "@/features/services/components/registry-credential-section";
import { RegistryCredentialSelect } from "@/features/services/components/registry-credential-select";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
  if (!Element.prototype.scrollIntoView) {
    Element.prototype.scrollIntoView = () => {};
  }
});

const credentialsState: {
  credentials: RegistryCredentialView[];
  loading: boolean;
  error: Error | undefined;
} = {
  credentials: [],
  loading: false,
  error: undefined,
};

const refetch = vi.fn();
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({
      ...credentialsState,
      refetch,
    }),
  }),
);

// w4/m670: a create lands in the list, as the refetch would bring it.
const createCredential = vi.fn(async (input: { name?: string }) => {
  credentialsState.credentials = [
    ...credentialsState.credentials,
    { ...PRIVATE_GHCR, id: "rgc-added", name: input.name ?? "" },
  ];
  return "rgc-added";
});
vi.mock(
  "@/features/registry-credentials/hooks/use-create-registry-credential",
  () => ({
    useCreateRegistryCredential: () => ({
      create: createCredential,
      busy: false,
    }),
  }),
);

const setRegistryCredential =
  vi.fn<
    (serviceId: string, registryCredentialId: string) => Promise<boolean>
  >();
vi.mock("@/features/services/hooks/use-registry-credential", () => ({
  useRegistryCredential: () => ({ setRegistryCredential, busy: false }),
}));

const PRIVATE_GHCR: RegistryCredentialView = {
  id: "rgc-private",
  name: "Private GHCR",
  registry: "GITHUB",
  host: "ghcr.io",
  username: "robot",
  expiresAt: null,
  status: "active",
  createdByEmail: null,
  createdAt: null,
  updatedAt: null,
};
const BACKUP_GHCR: RegistryCredentialView = {
  ...PRIVATE_GHCR,
  id: "rgc-backup",
  name: "Backup GHCR",
};

function renderInRouter(component: React.ReactNode) {
  const rootRoute = createRootRoute();
  const indexRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => component,
  });
  const settingsRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/workspace/settings",
    component: () => null,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([indexRoute, settingsRoute]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

beforeEach(() => {
  credentialsState.credentials = [PRIVATE_GHCR, BACKUP_GHCR];
  credentialsState.loading = false;
  credentialsState.error = undefined;
  setRegistryCredential.mockReset();
  setRegistryCredential.mockResolvedValue(true);
  createCredential.mockClear();
  refetch.mockClear();
});

/** Add credential → fill Render's dialog for GHCR → Add Credential. */
async function addFromDropdown(
  user: ReturnType<typeof userEvent.setup>,
  combobox: HTMLElement,
) {
  await user.click(combobox);
  const options = screen.getAllByRole("option");
  expect(options[0]).toHaveTextContent("Add credential");
  await user.click(options[0]);
  const dialog = await screen.findByRole("dialog");
  await user.type(within(dialog).getByLabelText("Name"), "Added GHCR");
  await user.click(within(dialog).getByRole("combobox", { name: "Registry" }));
  await user.click(await screen.findByRole("option", { name: "GitHub" }));
  await user.type(within(dialog).getByLabelText("Username"), "robot");
  await user.type(
    within(dialog).getByLabelText("Personal Access Token"),
    "ghp_token",
  );
  await user.click(
    within(dialog).getByRole("button", { name: "Add Credential" }),
  );
}

describe("RegistryCredentialSelect", () => {
  it("maps the None option to an explicit empty string", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderInRouter(
      <RegistryCredentialSelect
        id="credential"
        value="rgc-private"
        onValueChange={onChange}
        description="Private image credential"
      />,
    );

    await user.click(
      await screen.findByRole("combobox", { name: "Registry Credential" }),
    );
    await user.click(
      screen.getByRole("option", { name: "No credential — public image" }),
    );

    expect(onChange).toHaveBeenCalledWith("");
  });

  it("adds a credential in place and selects it, refreshing the list", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderInRouter(
      <RegistryCredentialSelect
        id="credential"
        value="rgc-private"
        onValueChange={onChange}
        description="Private image credential"
      />,
    );
    await addFromDropdown(
      user,
      await screen.findByRole("combobox", { name: "Registry Credential" }),
    );

    expect(createCredential).toHaveBeenCalledWith(
      expect.objectContaining({ registry: "GITHUB", name: "Added GHCR" }),
    );
    // Choosing Add credential never handed the sentinel over; the new id did.
    expect(onChange.mock.calls).toEqual([["rgc-added"]]);
    expect(refetch).toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("cancelling the dialog keeps the selection", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    renderInRouter(
      <RegistryCredentialSelect
        id="credential"
        value="rgc-private"
        onValueChange={onChange}
        description="Private image credential"
      />,
    );
    const combobox = await screen.findByRole("combobox", {
      name: "Registry Credential",
    });
    combobox.focus();
    await user.keyboard("{Enter}{Home}");
    expect(
      screen.getByRole("option", { name: "Add credential" }),
    ).toHaveFocus();
    await user.keyboard("{Enter}");
    const dialog = await screen.findByRole("dialog");
    // The closing list leaves focus in the dialog, not on its own trigger.
    await waitFor(() =>
      expect(within(dialog).getByLabelText("Name")).toHaveFocus(),
    );
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(onChange).not.toHaveBeenCalled();
    expect(combobox).toHaveTextContent("Private GHCR (ghcr.io)");
    // The option that opened the dialog went with its list.
    await waitFor(() => expect(combobox).toHaveFocus());
  });

  // bex-api lets only `can_manage` members create a credential.
  it("offers no Add credential to a member who may not create one", async () => {
    vi.mocked(useCapabilities).mockReturnValue({
      ...vi.mocked(useCapabilities)(),
      canManage: false,
    });
    const user = userEvent.setup();
    renderInRouter(
      <RegistryCredentialSelect
        id="credential"
        value=""
        onValueChange={vi.fn()}
        description="Private image credential"
      />,
    );
    await user.click(
      await screen.findByRole("combobox", { name: "Registry Credential" }),
    );
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual([
      "No credential — public image",
      "Private GHCR (ghcr.io)",
      "Backup GHCR (ghcr.io)",
    ]);
  });

  // w4/735: Render's service image forms keep only the credentials whose
  // registry is the image's; an image on a host Render cannot name, and every
  // page that passes no image, list them all.
  describe("narrowed to the image's registry", () => {
    const DOCKER_HUB: RegistryCredentialView = {
      ...PRIVATE_GHCR,
      id: "rgc-hub",
      name: "Hub",
      registry: "DOCKER",
      host: "docker.io",
    };
    const SELF_HOSTED: RegistryCredentialView = {
      ...PRIVATE_GHCR,
      id: "rgc-self",
      name: "Own registry",
      registry: null,
      host: "registry.example.com",
    };
    // w27/m1136: a credential for every ECR account and region.
    const ECR: RegistryCredentialView = {
      ...PRIVATE_GHCR,
      id: "rgc-ecr",
      name: "Production",
      registry: "AWS_ECR",
      host: "",
    };
    const ALL = [
      "Add credential",
      "No credential — public image",
      "Private GHCR (ghcr.io)",
      "Hub (docker.io)",
      "Own registry (registry.example.com)",
      "Production (AWS ECR)",
    ];

    async function listed(image: string | undefined, value = "") {
      credentialsState.credentials = [
        PRIVATE_GHCR,
        DOCKER_HUB,
        SELF_HOSTED,
        ECR,
      ];
      const user = userEvent.setup();
      renderInRouter(
        <RegistryCredentialSelect
          id="credential"
          value={value}
          onValueChange={vi.fn()}
          description="Private image credential"
          image={image}
        />,
      );
      await user.click(
        await screen.findByRole("combobox", { name: "Registry Credential" }),
      );
      return screen
        .getAllByRole("option")
        .map((option) => option.textContent?.trim());
    }

    it("lists only GitHub credentials for a GHCR image", async () => {
      expect(await listed("ghcr.io/acme/web:1")).toEqual([
        "Add credential",
        "No credential — public image",
        "Private GHCR (ghcr.io)",
      ]);
    });

    it("lists only Docker credentials for a Docker Hub image", async () => {
      expect(await listed("acme/web:1")).toEqual([
        "Add credential",
        "No credential — public image",
        "Hub (docker.io)",
      ]);
    });

    it("lists an ECR credential without a host for an ECR image", async () => {
      expect(
        await listed("123456789012.dkr.ecr.eu-west-1.amazonaws.com/web:1"),
      ).toEqual([
        "Add credential",
        "No credential — public image",
        "Production (AWS ECR)",
      ]);
    });

    it("lists every credential for a self-hosted image", async () => {
      expect(await listed("registry.example.com/web:1")).toEqual(ALL);
    });

    it("lists every credential before the image names a host", async () => {
      expect(await listed("")).toEqual(ALL);
    });

    it("lists every credential where no image is given", async () => {
      expect(await listed(undefined)).toEqual(ALL);
    });

    it("keeps the chosen credential listed after the image moves registry", async () => {
      expect(await listed("ghcr.io/acme/web:1", "rgc-hub")).toEqual([
        "Add credential",
        "No credential — public image",
        "Private GHCR (ghcr.io)",
        "Hub (docker.io)",
      ]);
    });
  });

  it("links an empty credential list to the settings panel", async () => {
    credentialsState.credentials = [];
    renderInRouter(
      <RegistryCredentialSelect
        id="credential"
        value=""
        onValueChange={vi.fn()}
        description="Private image credential"
      />,
    );

    expect(
      await screen.findByText("No stored registry credentials are available."),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Manage registry credentials" }),
    ).toHaveAttribute("href", "/workspace/settings#registry-credentials");
  });
});

describe("RegistryCredentialRow", () => {
  it("changes the binding and refreshes after success", async () => {
    const user = userEvent.setup();
    const onChanged = vi.fn();
    renderInRouter(
      <RegistryCredentialRow
        serviceId="srv-web"
        registryCredentialId="rgc-private"
        onChanged={onChanged}
      />,
    );

    await user.click(
      await screen.findByRole("combobox", { name: "Registry Credential" }),
    );
    await user.click(screen.getByRole("option", { name: /Backup GHCR/ }));
    await user.click(screen.getByRole("button", { name: "Save credential" }));

    expect(setRegistryCredential).toHaveBeenCalledWith("srv-web", "rgc-backup");
    expect(onChanged).toHaveBeenCalledOnce();
  });

  // w4/m670: Settings → Image adds one in place too; Save binds it.
  it("adds a credential from Settings and saves it as the binding", async () => {
    const user = userEvent.setup();
    renderInRouter(
      <RegistryCredentialRow
        serviceId="srv-web"
        registryCredentialId="rgc-private"
      />,
    );
    await addFromDropdown(
      user,
      await screen.findByRole("combobox", { name: "Registry Credential" }),
    );
    expect(
      screen.getByRole("combobox", { name: "Registry Credential" }),
    ).toHaveTextContent("Added GHCR (ghcr.io)");
    await user.click(screen.getByRole("button", { name: "Save credential" }));

    expect(setRegistryCredential).toHaveBeenCalledWith("srv-web", "rgc-added");
  });

  it("clears the current binding with the backend's explicit empty value", async () => {
    const user = userEvent.setup();
    renderInRouter(
      <RegistryCredentialRow
        serviceId="srv-web"
        registryCredentialId="rgc-private"
      />,
    );

    await user.click(
      await screen.findByRole("combobox", { name: "Registry Credential" }),
    );
    await user.click(
      screen.getByRole("option", { name: "No credential — public image" }),
    );
    await user.click(screen.getByRole("button", { name: "Save credential" }));

    expect(setRegistryCredential).toHaveBeenCalledWith("srv-web", "");
  });

  // w22/161: the row follows the saved credential until someone picks one,
  // as a 25 s poll or a save elsewhere on the page brings a newer service.
  describe("against a newer saved service", () => {
    /** Renders the row; `refetch` hands it a newer copy of the service. */
    async function renderRow(saved: string | null) {
      let setService!: (service: {
        registryCredentialId: string | null;
      }) => void;
      function Page() {
        const [service, set] = useState({ registryCredentialId: saved });
        setService = set;
        return (
          <RegistryCredentialRow
            serviceId="srv-web"
            registryCredentialId={service.registryCredentialId}
          />
        );
      }
      renderInRouter(<Page />);
      const combobox = await screen.findByRole("combobox", {
        name: "Registry Credential",
      });
      return {
        user: userEvent.setup(),
        combobox,
        saveButton: () =>
          screen.getByRole("button", { name: "Save credential" }),
        refetch: (id: string | null) =>
          act(() => setService({ registryCredentialId: id })),
      };
    }

    it("shows another person's change in an untouched row, with Save off", async () => {
      const { combobox, saveButton, refetch } = await renderRow("rgc-private");
      refetch("rgc-backup");
      expect(combobox).toHaveTextContent("Backup GHCR (ghcr.io)");
      expect(saveButton()).toBeDisabled();
      refetch(null);
      expect(combobox).toHaveTextContent("No credential — public image");
      expect(saveButton()).toBeDisabled();
    });

    it("keeps a picked credential, no credential included, through a refetch", async () => {
      const { user, combobox, saveButton, refetch } =
        await renderRow("rgc-private");
      await user.click(combobox);
      await user.click(
        screen.getByRole("option", { name: "No credential — public image" }),
      );
      refetch("rgc-private");
      expect(combobox).toHaveTextContent("No credential — public image");
      expect(saveButton()).toBeEnabled();
      await user.click(saveButton());
      expect(setRegistryCredential).toHaveBeenCalledWith("srv-web", "");
    });

    it("shows the stored credential after a save, then follows newer copies", async () => {
      const { user, combobox, saveButton, refetch } =
        await renderRow("rgc-private");
      // The mutation's answer lands in the Apollo cache before it resolves.
      setRegistryCredential.mockImplementationOnce(async (_service, id) => {
        refetch(id);
        return true;
      });
      await user.click(combobox);
      await user.click(screen.getByRole("option", { name: /Backup GHCR/ }));
      await user.click(saveButton());
      expect(combobox).toHaveTextContent("Backup GHCR (ghcr.io)");
      expect(saveButton()).toBeDisabled();
      refetch("rgc-private");
      expect(combobox).toHaveTextContent("Private GHCR (ghcr.io)");
      expect(saveButton()).toBeDisabled();
    });
  });
});
