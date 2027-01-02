import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n from "@/i18n/init";
import de from "@/features/services/locales/de";
import es from "@/features/services/locales/es";
import ja from "@/features/services/locales/ja";
import ko from "@/features/services/locales/ko";
import pt from "@/features/services/locales/pt";
import ru from "@/features/services/locales/ru";
import { UndeployableImageFailureCode } from "@/graphql/schema-types";
import { ServiceSourcePicker } from "@/features/services/components/service-source-picker";
import type { ImageCheckMessages } from "@/features/services/lib/image-check-messages";
import type { ImageCheck } from "@/features/services/hooks/use-image-check";

// w1/m673: the image tab shows Render's isDeployableImage states — a spinner
// while it checks, a check mark or a caution after — and Render's sentence for
// each answer, in the create form and in Settings' Update source. The check's
// state is handed in; useImageCheck has its own tests. w1/173: the field's
// label, Settings' description, the sentence for a reference the field
// refuses, and Settings' Git-repository hint are Render's words too.

// The repository reads behind Branch fields (w2/m863): the tests here run
// without an Apollo client, so no branch is looked up.
vi.mock("@/features/git/hooks/use-branch-lookup", () => ({
  useBranchLookup: () => ({
    checkBranch: async () => ({ status: "unchecked" }),
    refBranch: async () => null,
  }),
}));
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({
    repos: [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  useGitConnection: () => ({
    connection: { connected: true },
    loading: false,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-on-git-connections-change", () => ({
  useOnGitConnectionsChange: () => {},
}));
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: () => ({ connect: vi.fn(), busy: false }),
}));
vi.mock("@/features/git/components/git-credentials-menu", () => ({
  GitCredentialsMenu: () => null,
}));
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({
      credentials: [
        {
          id: "rgc-ghcr",
          name: "GHCR",
          registry: "GITHUB",
          host: "ghcr.io",
          username: "robot",
          expiresAt: null,
          status: "active",
          createdAt: null,
        },
      ],
      loading: false,
      error: undefined,
      refetch: vi.fn(),
    }),
  }),
);
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => ({ canManage: true }),
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: ({ children, ...props }: { children: React.ReactNode }) => (
    <a {...props}>{children}</a>
  ),
}));

function check(
  status: ImageCheck["status"],
  failureCode: UndeployableImageFailureCode | null = null,
  withCredential = false,
): ImageCheck {
  return { status, failureCode, withCredential, notePaste: vi.fn() };
}

function renderField({
  state,
  messages,
  value = "ghcr.io/acme/app:1",
  credentialId = "",
  serverError = null,
  label = "Image URL",
}: {
  state: ImageCheck;
  messages: ImageCheckMessages;
  value?: string;
  credentialId?: string;
  serverError?: string | null;
  label?: string;
}) {
  const onChange = vi.fn();
  render(
    <ServiceSourcePicker
      tab="image"
      onTabChange={vi.fn()}
      selectedRepo={null}
      onSelectRepo={vi.fn()}
      gitUrl=""
      onGitUrlChange={vi.fn()}
      image={{
        value,
        onChange,
        registryCredentialId: credentialId,
        onRegistryCredentialChange: vi.fn(),
        serverError,
        check: { state, messages },
      }}
    />,
  );
  return { onChange, input: screen.getByLabelText(label) };
}

const line = () => screen.getByTestId("image-message-line");
// The sentence the line shows, without the invisible sizers.
const shown = () =>
  within(line())
    .queryAllByText(/./)
    .filter((p) => p.getAttribute("aria-hidden") !== "true")
    .map((p) => p.textContent);

const NO_PUBLIC =
  "No public image found. It looks like you may be using a private image - please add a credential or check the image URL for mistakes.";
const DESCRIPTION = "The image URL for your external image.";
const FULL_NAME = "Please supply the full name of the image.";
const INVALID_URL = "The provided image URL is invalid.";
const GIT_HINT =
  "Invalid image URL – did you mean to deploy a Git repository instead?";
// Settings describes the field before the line says anything.
const described = (messages: ImageCheckMessages, sentence: string) =>
  messages === "update" ? `${DESCRIPTION} ${sentence}` : sentence;

describe("the image field's check", () => {
  it.each([
    [UndeployableImageFailureCode.DoesNotExist, false, NO_PUBLIC],
    [
      UndeployableImageFailureCode.DoesNotExist,
      true,
      "The provided image URL and registry credential are invalid.",
    ],
    [
      UndeployableImageFailureCode.InvalidInputUrl,
      false,
      "The provided image URL is invalid.",
    ],
    [
      UndeployableImageFailureCode.InvalidRegistryCredential,
      true,
      "The provided registry credential is invalid.",
    ],
    [
      UndeployableImageFailureCode.UnsupportedPlatform,
      false,
      "The provided image URL points to an image with an invalid platform. Images must be built with the platform linux/amd64.",
    ],
    [
      UndeployableImageFailureCode.ImageTooLarge,
      false,
      "This Docker image's compressed size is larger than the allowed limit.",
    ],
    [null, false, "An error occurred."],
  ])(
    "says Render's sentence for %s (credential: %s), with the caution mark",
    (code, withCredential, sentence) => {
      for (const messages of ["create", "update"] as const) {
        const { input } = renderField({
          state: check("failed", code, withCredential),
          messages,
          credentialId: withCredential ? "rgc-ghcr" : "",
        });
        expect(screen.getByRole("alert")).toHaveTextContent(sentence);
        expect(input).toHaveAttribute("aria-invalid", "true");
        expect(input).toHaveAccessibleDescription(
          described(messages, sentence),
        );
        // A credential that failed with the image says the same, beside its help.
        if (withCredential) {
          const credential = screen.getByRole("combobox");
          expect(credential).toHaveAttribute("aria-invalid", "true");
          expect(credential).toHaveAccessibleDescription(
            expect.stringContaining(`${sentence} `),
          );
        }
        expect(screen.getByTestId("image-check-caution")).toBeInTheDocument();
        document.body.innerHTML = "";
      }
    },
  );

  it("shows a spinner while checking, and the create form keeps its helper line", () => {
    renderField({ state: check("checking"), messages: "create" });
    expect(
      screen.getByRole("status", { name: "Checking the image" }),
    ).toBeInTheDocument();
    expect(shown()).toEqual(["Deploy an image from a Docker registry"]);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("marks a deployable image and keeps the create form's helper line, as Render's create flow does", () => {
    renderField({ state: check("deployable"), messages: "create" });
    expect(screen.getByTestId("image-check-success")).toBeInTheDocument();
    expect(shown()).toEqual(["Deploy an image from a Docker registry"]);
  });

  it.each([
    [false, "This is a public image that can be accessed without credentials."],
    [
      true,
      "We were able to authorize access to this image with the selected credential.",
    ],
  ])(
    "says why a deployable image is in Settings (credential: %s)",
    (withCredential, sentence) => {
      renderField({
        state: check("deployable", null, withCredential),
        messages: "update",
        credentialId: withCredential ? "rgc-ghcr" : "",
      });
      expect(shown()).toEqual([sentence]);
      expect(screen.getByTestId("image-check-success")).toBeInTheDocument();
    },
  );

  it("says nothing in Settings while it checks, holding the line's height", () => {
    renderField({ state: check("checking"), messages: "update" });
    expect(shown()).toEqual([]);
    // Every sentence the line can say is there, invisible, so the line is as
    // tall as the longest one whatever it shows.
    const sizers = within(line())
      .getAllByText(/./)
      .filter((p) => p.getAttribute("aria-hidden") === "true")
      .map((p) => p.textContent);
    expect(sizers).toContain(NO_PUBLIC);
    expect(sizers).toContain(
      "We were able to authorize access to this image with the selected credential.",
    );
  });

  it("labels the field Image URL, and describes it in Settings as Render's Update Image does", () => {
    const { input } = renderField({
      state: check("idle"),
      messages: "create",
    });
    expect(input).toHaveAccessibleName("Image URL");
    expect(screen.queryByText(DESCRIPTION)).not.toBeInTheDocument();
    document.body.innerHTML = "";
    const updated = renderField({ state: check("idle"), messages: "update" });
    expect(updated.input).toHaveAccessibleName("Image URL");
    expect(updated.input).toHaveAccessibleDescription(DESCRIPTION);
  });

  // Render's client sends no check for a path it cannot parse and says its
  // own sentence. A reference bex-api refuses for its length or its registry
  // host is not checked either, and reads what the check answers for it.
  it.each([
    ["Not An Image", FULL_NAME],
    ["nginx:", FULL_NAME],
    ["ghcr.io/", FULL_NAME],
    [`ghcr.io/acme/${"a".repeat(512)}`, INVALID_URL],
    ["localhost:5000/app", INVALID_URL],
    ["10.0.0.1/acme/app", INVALID_URL],
  ])("refuses %j before any check with Render's words", (value, sentence) => {
    for (const messages of ["create", "update"] as const) {
      const { input } = renderField({
        state: check("idle"),
        messages,
        value,
      });
      expect(screen.getByRole("alert")).toHaveTextContent(sentence);
      expect(input).toHaveAttribute("aria-invalid", "true");
      expect(input).toHaveAccessibleDescription(described(messages, sentence));
      expect(screen.getByTestId("image-check-caution")).toBeInTheDocument();
      document.body.innerHTML = "";
    }
  });

  it("puts the field's own refusal and the server's before the check", () => {
    renderField({
      state: check("idle"),
      messages: "create",
      value: "Not An Image",
      serverError: "image registry host is not trusted",
    });
    expect(screen.getByRole("alert")).toHaveTextContent(FULL_NAME);
    document.body.innerHTML = "";
    renderField({
      state: check("deployable"),
      messages: "create",
      serverError: "image registry host is not trusted",
    });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "image registry host is not trusted",
    );
  });

  // Render's Update Image dialog (its UHe notice): a refused URL that
  // matches /^(git@)?git(hub|lab).com(\/|:)/i on the path its parser keeps.
  it.each([
    [
      "github.com/acme/app",
      check("failed", UndeployableImageFailureCode.DoesNotExist),
    ],
    [
      "GitLab.com/acme/app",
      check("failed", UndeployableImageFailureCode.InvalidInputUrl),
    ],
    ["gitlab.com/acme/app:1", check("failed", null)],
    ["gitlab.com:acme/app", check("idle")],
    ["git@github.com:acme/app.git", check("idle")],
  ])("says Render's Git-repository hint in Settings for %j", (value, state) => {
    const { input } = renderField({ state, messages: "update", value });
    expect(screen.getByRole("alert")).toHaveTextContent(GIT_HINT);
    expect(input).toHaveAccessibleDescription(`${DESCRIPTION} ${GIT_HINT}`);
    expect(screen.getByTestId("image-check-caution")).toBeInTheDocument();
  });

  it.each([
    // Render's create form has no hint.
    [
      "create",
      "github.com/acme/app",
      check("failed", UndeployableImageFailureCode.DoesNotExist),
      NO_PUBLIC,
    ],
    // Render's parser makes these docker.io paths, which never match.
    [
      "update",
      "github.com:latest",
      check("failed", UndeployableImageFailureCode.DoesNotExist),
      NO_PUBLIC,
    ],
    ["update", "github.com/acme/", check("idle"), FULL_NAME],
    // The server's refusal of a save keeps its own words.
    [
      "update",
      "github.com/acme/app",
      check("deployable"),
      "image registry host is not trusted",
    ],
  ] as const)(
    "keeps the %s form's own sentence for %j",
    (messages, value, state, sentence) => {
      renderField({
        state,
        messages,
        value,
        serverError:
          messages === "update" && state.status === "deployable"
            ? sentence
            : null,
      });
      expect(screen.getByRole("alert")).toHaveTextContent(sentence);
      expect(
        screen.queryByText(GIT_HINT, { ignore: "[aria-hidden]" }),
      ).not.toBeInTheDocument();
    },
  );

  it("holds the hint's height only in Settings, where it can show", () => {
    const sizers = () =>
      within(line())
        .getAllByText(/./)
        .filter((p) => p.getAttribute("aria-hidden") === "true")
        .map((p) => p.textContent);
    renderField({ state: check("checking"), messages: "update" });
    expect(sizers()).toEqual(expect.arrayContaining([GIT_HINT, FULL_NAME]));
    document.body.innerHTML = "";
    renderField({ state: check("checking"), messages: "create" });
    expect(sizers()).toContain(FULL_NAME);
    expect(sizers()).not.toContain(GIT_HINT);
  });

  it("disables the credential select for a deployable public image, as Render does", () => {
    renderField({ state: check("deployable"), messages: "create" });
    expect(
      screen.getByRole("combobox", { name: /Registry credential/i }),
    ).toBeDisabled();
  });

  it("keeps the credential select open after a failure, and marks a chosen credential that failed", () => {
    renderField({
      state: check("failed", UndeployableImageFailureCode.DoesNotExist),
      messages: "create",
    });
    const select = screen.getByRole("combobox", {
      name: /Registry credential/i,
    });
    expect(select).toBeEnabled();
    expect(select).not.toHaveAttribute("aria-invalid");
    document.body.innerHTML = "";
    renderField({
      state: check(
        "failed",
        UndeployableImageFailureCode.InvalidRegistryCredential,
        true,
      ),
      messages: "create",
      credentialId: "rgc-ghcr",
    });
    expect(
      screen.getByRole("combobox", { name: /Registry credential/i }),
    ).toHaveAttribute("aria-invalid", "true");
  });

  // w4/735: Render's two service image forms (create, Update Image) list only
  // the image registry's credentials; a Build Source's image tab, which has
  // no check, lists them all.
  const credentialOptions = async (
    user: ReturnType<typeof userEvent.setup>,
  ) => {
    await user.click(
      screen.getByRole("combobox", { name: /Registry credential/i }),
    );
    return screen
      .getAllByRole("option")
      .map((option) => option.textContent?.trim());
  };

  it.each(["create", "update"] as const)(
    "lists only the image registry's credentials in the %s form",
    async (messages) => {
      const user = userEvent.setup();
      renderField({
        state: check("failed", UndeployableImageFailureCode.DoesNotExist),
        messages,
        value: "acme/private-app:1",
      });
      expect(await credentialOptions(user)).toEqual([
        "Add credential",
        "No credential — public image",
      ]);
    },
  );

  it("lists every credential on a Build Source's image tab", async () => {
    const user = userEvent.setup();
    render(
      <ServiceSourcePicker
        tab="image"
        onTabChange={vi.fn()}
        selectedRepo={null}
        onSelectRepo={vi.fn()}
        gitUrl=""
        onGitUrlChange={vi.fn()}
        image={{
          value: "acme/private-app:1",
          onChange: vi.fn(),
          registryCredentialId: "",
          onRegistryCredentialChange: vi.fn(),
        }}
      />,
    );
    expect(await credentialOptions(user)).toEqual([
      "Add credential",
      "No credential — public image",
      "GHCR (ghcr.io)",
    ]);
  });
});

// w1/233: Render's image field rewrites its value on each change and paste
// (the RegistryIcon chunk's rewrite, read 2026-12-07): a leading `http://`,
// `https://` or `docker pull` is dropped, and a Docker Hub page left after
// that becomes the image its path names. The create form, Settings' Update
// Source and a new Build Source's image tab share the field.
describe("the image field's rewrite of a URL or docker pull command", () => {
  const FORMS = [
    ["create form", "create"],
    ["Update Source", "update"],
    ["Build Source", undefined],
  ] as const;

  function EditableField({
    messages,
    state,
  }: {
    messages?: ImageCheckMessages;
    state: ImageCheck;
  }) {
    const [value, setValue] = useState("");
    return (
      <ServiceSourcePicker
        tab="image"
        onTabChange={vi.fn()}
        selectedRepo={null}
        onSelectRepo={vi.fn()}
        gitUrl=""
        onGitUrlChange={vi.fn()}
        image={{
          value,
          onChange: setValue,
          registryCredentialId: "",
          onRegistryCredentialChange: vi.fn(),
          check: messages ? { state, messages } : undefined,
        }}
      />
    );
  }

  function renderEditable(
    messages?: ImageCheckMessages,
    state = check("idle"),
  ) {
    const user = userEvent.setup();
    render(<EditableField messages={messages} state={state} />);
    return { user, state, input: screen.getByLabelText("Image URL") };
  }

  it.each([
    ["http://ghcr.io/acme/app:1", "ghcr.io/acme/app:1"],
    ["https://ghcr.io/acme/app:1", "ghcr.io/acme/app:1"],
    ["  https://  ghcr.io/acme/app:1  ", "ghcr.io/acme/app:1"],
    ["docker pull nginx:1.27", "nginx:1.27"],
    ["docker pull   ghcr.io/acme/app  ", "ghcr.io/acme/app"],
    ["https://hub.docker.com/_/nginx", "library/nginx"],
    ["https://registry.hub.docker.com/_/nginx", "library/nginx"],
    ["https://hub.docker.com/r/bitnami/redis", "bitnami/redis"],
    [
      "https://hub.docker.com/layers/library/nginx/1.27/images/sha256-abc",
      "library/nginx:1.27",
    ],
    ["docker pull hub.docker.com/_/redis", "library/redis"],
    ["https://hub.docker.com/r/acme", "acme/"],
  ])("rewrites a pasted %j to %j in every form", async (pasted, image) => {
    for (const [, messages] of FORMS) {
      const { user, input } = renderEditable(messages);
      await user.click(input);
      await user.paste(pasted);
      expect(input).toHaveValue(image);
      document.body.innerHTML = "";
    }
  });

  // Typed a key at a time, the prefix goes as the first character after it
  // lands (`https://g` is `g`); a Docker Hub page is then typed bare and kept.
  it.each([
    ["https://ghcr.io/acme/app:1", "ghcr.io/acme/app:1"],
    ["docker pull nginx", "nginx"],
    ["https://hub.docker.com/_/nginx", "hub.docker.com/_/nginx"],
  ])("rewrites %j as it is typed in every form", async (typed, image) => {
    for (const [, messages] of FORMS) {
      const { user, input } = renderEditable(messages);
      await user.type(input, typed);
      expect(input).toHaveValue(image);
      document.body.innerHTML = "";
    }
  });

  // Render's rewrite needs a dropped prefix, matches it case-sensitively, and
  // a value it would empty stays as it is.
  it.each([
    "hub.docker.com/_/nginx",
    "HTTPS://ghcr.io/acme/app",
    "Docker pull nginx",
    "https://",
    "https://hub.docker.com/",
    "ghcr.io/acme/app:1",
  ])("leaves %j as it is", async (pasted) => {
    for (const [, messages] of FORMS) {
      const { user, input } = renderEditable(messages);
      await user.click(input);
      await user.paste(pasted);
      expect(input).toHaveValue(pasted);
      document.body.innerHTML = "";
    }
  });

  it("checks a paste it rewrites at once, and waits for the pause after any other", async () => {
    for (const messages of ["create", "update"] as const) {
      const rewritten = renderEditable(messages);
      await rewritten.user.click(rewritten.input);
      await rewritten.user.paste("docker pull nginx");
      expect(rewritten.state.notePaste).toHaveBeenCalled();
      document.body.innerHTML = "";

      const plain = renderEditable(messages);
      await plain.user.click(plain.input);
      await plain.user.paste("nginx");
      expect(plain.input).toHaveValue("nginx");
      expect(plain.state.notePaste).not.toHaveBeenCalled();
      document.body.innerHTML = "";
    }
  });

  it.each(["paste", "type"] as const)(
    "gives a GitHub URL Settings' Git-repository hint once its https:// is dropped (%s)",
    async (how) => {
      const { user, input } = renderEditable(
        "update",
        check("failed", UndeployableImageFailureCode.DoesNotExist),
      );
      if (how === "paste") {
        await user.click(input);
        await user.paste("https://github.com/acme/app");
      } else {
        await user.type(input, "https://github.com/acme/app");
      }
      expect(input).toHaveValue("github.com/acme/app");
      expect(screen.getByRole("alert")).toHaveTextContent(GIT_HINT);
      expect(input).toHaveAccessibleDescription(`${DESCRIPTION} ${GIT_HINT}`);
    },
  );
});

// The label, Settings' description, the full-name sentence and the Git hint in
// every language the dashboard ships (w1/173).
describe("the image field's words in every language", () => {
  const catalogs = { de, es, ja, ko, pt, ru };
  afterEach(async () => {
    await act(async () => {
      await i18n.changeLanguage("en");
    });
  });

  it.each([
    ["en", "Image URL", DESCRIPTION, FULL_NAME, GIT_HINT],
    [
      "de",
      "Image-URL",
      "Die Image-URL deines externen Images.",
      "Bitte gib den vollständigen Namen des Images an.",
      "Ungültige Image-URL – wolltest du stattdessen ein Git-Repository bereitstellen?",
    ],
    [
      "es",
      "URL de la imagen",
      "La URL de tu imagen externa.",
      "Indica el nombre completo de la imagen.",
      "URL de imagen no válida: ¿querías desplegar un repositorio Git en su lugar?",
    ],
    [
      "ja",
      "イメージ URL",
      "外部イメージのイメージ URL です。",
      "イメージの完全な名前を入力してください。",
      "イメージ URL が無効です。Git リポジトリをデプロイするつもりでしたか？",
    ],
    [
      "ko",
      "이미지 URL",
      "외부 이미지의 이미지 URL입니다.",
      "이미지의 전체 이름을 입력하세요.",
      "이미지 URL이 유효하지 않습니다. Git 리포지토리를 배포하려고 하셨나요?",
    ],
    [
      "pt",
      "URL da imagem",
      "A URL da sua imagem externa.",
      "Informe o nome completo da imagem.",
      "URL de imagem inválida – você queria implantar um repositório Git em vez disso?",
    ],
    [
      "ru",
      "URL образа",
      "URL вашего внешнего образа.",
      "Укажите полное имя образа.",
      "Недействительный URL образа — возможно, вы хотели развернуть Git-репозиторий?",
    ],
    [
      "zh",
      "镜像 URL",
      "外部镜像的镜像 URL。",
      "请提供镜像的完整名称。",
      "镜像 URL 无效——你是想部署 Git 仓库吗？",
    ],
  ])("%s", async (lng, label, description, fullName, gitHint) => {
    const catalog = catalogs[lng as keyof typeof catalogs];
    if (catalog) {
      i18n.addResourceBundle(lng, "translation", catalog, true, true);
    }
    await act(async () => {
      await i18n.changeLanguage(lng);
    });
    const shownAlert = () => screen.getByRole("alert").textContent;

    const created = renderField({
      state: check("idle"),
      messages: "create",
      value: "Not An Image",
      label,
    });
    expect(created.input).toHaveAccessibleName(label);
    expect(shownAlert()).toBe(fullName);
    document.body.innerHTML = "";

    const updated = renderField({
      state: check("failed", UndeployableImageFailureCode.DoesNotExist),
      messages: "update",
      value: "github.com/acme/app",
      label,
    });
    expect(updated.input).toHaveAccessibleDescription(
      `${description} ${gitHint}`,
    );
    expect(shownAlert()).toBe(gitHint);
  });
});
