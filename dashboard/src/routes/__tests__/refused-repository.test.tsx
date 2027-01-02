import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { toast } from "sonner";
import i18n, { switchLanguage } from "@/i18n/init";
import { CreateBuildSourcePage } from "@/features/build-sources/components/create-build-source-page";
import { ServiceSourceCard } from "@/features/services/components/service-source-card";
import { NewServicePage } from "@/features/services/pages/new-service-page";
import { fakeBexApi, type Answers } from "@/test/fake-bex-api";
import { loadLanguagesBeforeAll } from "@/test/languages";
import { codedGraphQLError } from "@/test/mocks/apollo";

/**
 * A repository that does not exist, or that bex-api may not read for the
 * workspace, pressed in each form that sends one (w3-routine/401). The pages
 * and their hooks are real, over a fake bex-api.
 */

vi.mock("sonner", () => ({ toast: { error: vi.fn(), success: vi.fn() } }));
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => children,
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext("tea-1");
});

const REFUSAL = codedGraphQLError("REPOSITORY_NOT_ACCESSIBLE");
const PICKED = "https://github.com/acme/api";

const ANSWERS: Record<string, Answers | Error> = {
  CreateService: REFUSAL,
  CreateBuildSource: REFUSAL,
  SetRepo: REFUSAL,
  InstanceTypes: {
    instanceTypes: [
      {
        __typename: "InstanceType",
        id: "starter",
        name: "Starter",
        cpu: "0.5",
        memory: "1Gi",
        monthlyUsd: "4.90",
        available: true,
      },
    ],
  },
  GitConnections: {
    gitConnections: [
      {
        __typename: "GitConnection",
        connected: true,
        accountLogin: "acme",
        installationId: 42,
        createdAt: "2026-08-29T00:00:00Z",
        installUrl: "https://github.com/settings/installations/42",
      },
    ],
  },
  Repos: {
    repos: [
      {
        __typename: "Repo",
        id: 1,
        fullName: "acme/api",
        private: false,
        defaultBranch: "main",
        htmlUrl: PICKED,
        cloneUrl: `${PICKED}.git`,
        accountLogin: "acme",
        installationId: 42,
      },
    ],
  },
  RepoRuntimeDetection: {},
  RepoBranches: { repoBranches: [] },
  GitRepoBranchesNamed: {},
};

type User = ReturnType<typeof userEvent.setup>;
const t = (key: string) => i18n.t(key);
const button = (key: string) => screen.getByRole("button", { name: t(key) });
const urlField = () =>
  screen.getByLabelText(t("services.createPublicUrlLabel"));
const openGitTab = async (user: User) =>
  user.click(
    await screen.findByRole("tab", { name: t("services.createTabPublicGit") }),
  );

/** Each form, the button that sends it, and what it sends. */
const FORMS = {
  "a new service": {
    page: <NewServicePage serviceType="web_service" search={{}} />,
    open: openGitTab,
    press: "services.createSubmitWeb",
    sends: ["CreateService", "repo"],
  },
  "a new Build Source": {
    page: <CreateBuildSourcePage />,
    open: openGitTab,
    press: "buildSources.createSubmit",
    sends: ["CreateBuildSource", "git.repoUrl"],
  },
  "Update Source": {
    page: (
      <ServiceSourceCard
        serviceId="srv-1"
        serviceType="web_service"
        repo={PICKED}
        branch="main"
        runtime="docker"
        imagePath={null}
        registryCredentialId={null}
        buildSourceId={null}
        startCommand={null}
      />
    ),
    open: async (user: User) => {
      await user.click(
        await screen.findByRole("button", { name: t("services.sourceEdit") }),
      );
      await openGitTab(user);
    },
    press: "services.sourceDeploy",
    sends: ["SetRepo", "repo"],
  },
} as const;

const SENTENCES = {
  en: {
    gitHub:
      "This repository does not exist, or bex's GitHub app cannot access it. Check the repository and the app's repository access.",
    otherHost:
      "This repository does not exist, or it is not public. Check its URL, or use a public repository.",
  },
  de: {
    gitHub:
      "Dieses Repository existiert nicht, oder die GitHub App von bex kann nicht darauf zugreifen. Prüfe das Repository und den Repository-Zugriff der App.",
    otherHost:
      "Dieses Repository existiert nicht oder ist nicht öffentlich. Prüfe die URL oder verwende ein öffentliches Repository.",
  },
} as const;

function open(page: ReactNode) {
  const { client, asked } = fakeBexApi(ANSWERS);
  const rootRoute = createRootRoute();
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      createRoute({
        getParentRoute: () => rootRoute,
        path: "/",
        component: () => page,
      }),
    ]),
    history: createMemoryHistory(),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  /** The repositories sent so far, by `operation`'s variable at `path`. */
  const sent = ([operation, path]: readonly [string, string]) =>
    asked
      .filter((read) => read.name === operation)
      .map((read) =>
        path
          .split(".")
          .reduce<unknown>(
            (at, key) => (at as Record<string, unknown>)[key],
            read.variables,
          ),
      );
  return { sent };
}

beforeEach(async () => {
  vi.clearAllMocks();
  await act(() => switchLanguage("en"));
});

describe("a repository that bex-api refuses", () => {
  loadLanguagesBeforeAll(["de"]);

  describe.each(Object.keys(FORMS) as (keyof typeof FORMS)[])(
    "in %s",
    (name) => {
      const form = FORMS[name];

      it.each(["en", "de"] as const)(
        "marks its URL with the reason in the reader's language until it changes (%s)",
        async (language) => {
          await act(() => switchLanguage(language));
          const user = userEvent.setup();
          const { sent } = open(form.page);
          await form.open(user);

          const refused: string[] = [];
          for (const [url, sentence] of [
            ["https://github.com/acme/missing", SENTENCES[language].gitHub],
            ["https://gitlab.com/acme/missing", SENTENCES[language].otherHost],
          ]) {
            await user.clear(urlField());
            await user.type(urlField(), url);
            expect(urlField()).not.toHaveAccessibleDescription();
            await user.click(button(form.press));

            // Once on the page, and at the field.
            expect(await screen.findByText(sentence)).toHaveRole("alert");
            expect(urlField()).toHaveAccessibleDescription(sentence);
            expect(urlField()).toHaveAttribute("aria-invalid", "true");
            await waitFor(() => expect(urlField()).toHaveFocus());
            refused.push(url);
            expect(sent(form.sends)).toEqual(refused);

            await user.type(urlField(), "x");
            expect(screen.queryByText(sentence)).toBeNull();
            expect(urlField()).toHaveAttribute("aria-invalid", "false");
          }
          expect(toast.error).not.toHaveBeenCalled();
        },
      );

      it("asks again on the next press", async () => {
        const user = userEvent.setup();
        const { sent } = open(form.page);
        await form.open(user);
        await user.clear(urlField());
        await user.type(urlField(), "https://github.com/acme/missing");
        await user.click(button(form.press));
        await screen.findByText(SENTENCES.en.gitHub);
        await waitFor(() => expect(urlField()).toHaveFocus());

        await user.click(button(form.press));
        await waitFor(() => expect(sent(form.sends)).toHaveLength(2));
        expect(await screen.findByText(SENTENCES.en.gitHub)).toBeVisible();
        await waitFor(() => expect(urlField()).toHaveFocus());
      });
    },
  );

  it.each(["a new service", "a new Build Source"] as const)(
    "says it under one picked from the list, and takes the keyboard to Edit (%s)",
    async (name) => {
      const form = FORMS[name];
      const user = userEvent.setup();
      open(form.page);
      await user.click(
        await screen.findByRole("button", { name: /acme\/api/ }),
      );
      await user.click(button(form.press));

      expect(await screen.findByText(SENTENCES.en.gitHub)).toHaveRole("alert");
      const edit = button("services.createSourceEditLabel");
      expect(edit).toHaveAccessibleDescription(SENTENCES.en.gitHub);
      await waitFor(() => expect(edit).toHaveFocus());
      expect(toast.error).not.toHaveBeenCalled();

      // The list is open again with the same one: the reason goes along.
      await user.click(edit);
      expect(
        screen.getByRole("button", { name: /acme\/api/ }),
      ).toHaveAccessibleDescription(SENTENCES.en.gitHub);
      await openGitTab(user);
      expect(screen.queryByText(SENTENCES.en.gitHub)).toBeNull();
    },
  );
});
