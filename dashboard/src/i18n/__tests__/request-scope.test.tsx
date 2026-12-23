import { describe, it, expect, afterEach, vi } from "vitest";
import { act } from "react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
import { I18nextProvider, getI18n, useTranslation } from "react-i18next";
import i18n, { switchLanguage } from "@/i18n/init";
import { defaultServerI18n, getServerI18n } from "@/i18n/server-instances";
import {
  activateLanguageOnServer,
  getActiveI18nOnServer,
  runWithRequestI18n,
} from "@/i18n/request-scope/server";
import { hydrateDocumentLanguage } from "@/i18n/hydrate-language";
import { resolveShellLanguage } from "@/i18n/shell-language";
import type { SupportedLanguage } from "@/i18n/config";
import zhResources from "@/i18n/resources-zh";
import { startInstance } from "@/start";

// A known key that exists in every catalog, so a render's language is
// unambiguous from its text. `test/setup.ts` preloads the zh bundle onto the
// shared singleton; the cached server instances load their own catalogs.
const KEY = "common.notFoundTitle";
const EN = "Page not found";
const ZH = "页面未找到";

function Probe() {
  const { t } = useTranslation();
  return <span>{t(KEY)}</span>;
}

/** What one SSR request renders, the way the root provider renders it. */
function renderRequest(): string {
  return renderToString(
    <I18nextProvider i18n={getActiveI18nOnServer()}>
      <Probe />
    </I18nextProvider>,
  );
}

const tick = () => new Promise<void>((r) => setTimeout(r, 0));

/** One SSR request: select its language, yield, then render. */
function request(lang: SupportedLanguage): Promise<string> {
  return runWithRequestI18n(async () => {
    await activateLanguageOnServer(lang);
    // Every request yields between selecting its language and rendering, so
    // the others interleave exactly there.
    await tick();
    return renderRequest();
  });
}

describe("w6/m103 Bug B — SSR per-request i18n isolation", () => {
  it("overlapping requests in en, zh and ru each render their own language", async () => {
    const ru = (await getServerI18n("ru")).t(KEY);
    expect(ru).not.toBe(EN);
    const html = await Promise.all(
      (["zh", "en", "ru", "zh", "en"] as const).map(request),
    );
    expect(html).toEqual([ZH, EN, ru, ZH, EN].map((t) => `<span>${t}</span>`));
  });

  it("a request renders the default language until its language is activated, the singleton outside any request", async () => {
    await runWithRequestI18n(async () => {
      expect(getActiveI18nOnServer()).toBe(defaultServerI18n());
      await activateLanguageOnServer("zh");
      expect(getActiveI18nOnServer()).toBe(await getServerI18n("zh"));
    });
    expect(getActiveI18nOnServer()).toBe(i18n);
  });
});

describe("w36/m1147 — cached read-only server instances", () => {
  it("a repeated request reuses its language's instance: no new instance, no catalog copy", async () => {
    const zh = await getServerI18n("zh");
    const createInstance = vi.spyOn(i18n, "createInstance");
    const parse = vi.spyOn(JSON, "parse");
    try {
      expect(await getServerI18n("zh")).toBe(zh);
      expect(await request("zh")).toBe(`<span>${ZH}</span>`);
      expect(createInstance).not.toHaveBeenCalled();
      expect(parse).not.toHaveBeenCalled();
    } finally {
      createInstance.mockRestore();
      parse.mockRestore();
    }
    // Each instance holds its catalog by reference, not a copy.
    expect(zh.getResourceBundle("zh", "translation")).toBe(zhResources);
    expect(zh.language).toBe("zh");
  });

  it("refuses every mutation, so no request can change what another renders", async () => {
    const zh = await getServerI18n("zh");
    const calls: Array<[string, () => unknown]> = [
      ["changeLanguage", () => zh.changeLanguage("en")],
      ["addResource", () => zh.addResource("zh", "translation", KEY, "x")],
      ["addResources", () => zh.addResources("zh", "translation", {})],
      [
        "addResourceBundle",
        () => zh.addResourceBundle("zh", "translation", {}, true, true),
      ],
      [
        "removeResourceBundle",
        () => zh.removeResourceBundle("zh", "translation"),
      ],
      ["setDefaultNamespace", () => zh.setDefaultNamespace("other")],
    ];
    for (const [name, call] of calls) {
      expect(call, name).toThrow(
        `${name}() on the shared "zh" server instance`,
      );
    }
    expect(zh.language).toBe("zh");
    expect(zh.t(KEY)).toBe(ZH);
  });

  it("renders through react-i18next without becoming its global default", async () => {
    const ru = await getServerI18n("ru");
    // useTranslation lazily attaches reportNamespaces to the instance it reads;
    // the instance is not frozen, so that render-time write succeeds.
    expect(
      renderToString(
        <I18nextProvider i18n={ru}>
          <Probe />
        </I18nextProvider>,
      ),
    ).toBe(`<span>${ru.t(KEY)}</span>`);
    // Only the client singleton registers through initReactI18next, so a
    // component outside any provider never reads a cached server instance.
    expect(getI18n()).toBe(i18n);
  });
});

describe("w36/m1147 — the i18n scope covers document requests only", () => {
  async function scoped(pathname: string, handlerType: "router" | "serverFn") {
    const [middleware] = (await startInstance.getOptions()).requestMiddleware!;
    const server = (
      middleware as unknown as {
        options: { server: (opts: unknown) => Promise<unknown> };
      }
    ).options.server;
    let active: unknown;
    await server({
      pathname,
      handlerType,
      next: () => {
        active = getActiveI18nOnServer();
        return {};
      },
    });
    return active !== i18n;
  }

  it("scopes a document render and skips server functions and server routes", async () => {
    expect(await scoped("/", "router")).toBe(true);
    expect(await scoped("/services/srv-1", "router")).toBe(true);
    expect(await scoped("/api-keys", "router")).toBe(true);
    expect(await scoped("/healthz", "router")).toBe(false);
    expect(await scoped("/api/sessions", "router")).toBe(false);
    expect(await scoped("/_serverFn/abc", "serverFn")).toBe(false);
  });
});

describe("w6/m103 — switchLanguage (the one client switch path)", () => {
  // Restore setup.ts's baseline (zh preloaded, language en) after mutating it.
  afterEach(async () => {
    i18n.addResourceBundle("zh", "translation", zhResources, true, true);
    await i18n.changeLanguage("en");
  });

  it("registers the lazy catalog before changing language (Bug A contract)", async () => {
    // Strip the setup.ts preload so the switch must honor the load-first
    // contract — the exact condition Bug A regressed under.
    i18n.removeResourceBundle("zh", "translation");
    await i18n.changeLanguage("en");
    expect(i18n.hasResourceBundle("zh", "translation")).toBe(false);

    await switchLanguage("zh");

    expect(i18n.hasResourceBundle("zh", "translation")).toBe(true);
    expect(i18n.language).toBe("zh");
  });
});

describe("w36/m1147 — hydrating a non-default-language document", () => {
  afterEach(async () => {
    i18n.addResourceBundle("zh", "translation", zhResources, true, true);
    await i18n.changeLanguage("en");
    document.documentElement.lang = "";
  });

  /**
   * Hydrate the zh markup a server request rendered into a client whose
   * singleton is on English with no zh catalog.
   */
  async function hydrateZhDocument(beforeHydrate: () => Promise<void>) {
    const html = await request("zh");
    i18n.removeResourceBundle("zh", "translation");
    await i18n.changeLanguage("en");
    await beforeHydrate();

    const container = document.createElement("div");
    container.innerHTML = html;
    document.body.appendChild(container);
    const recovered: unknown[] = [];
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    let root: ReturnType<typeof hydrateRoot> | undefined;
    await act(async () => {
      root = hydrateRoot(
        container,
        <I18nextProvider i18n={i18n}>
          <Probe />
        </I18nextProvider>,
        { onRecoverableError: (error) => recovered.push(error) },
      );
    });
    const text = container.textContent;
    act(() => root?.unmount());
    container.remove();
    errorSpy.mockRestore();
    return { recovered, text };
  }

  it("loads the dehydrated language first, so the first client render matches", async () => {
    const { recovered, text } = await hydrateZhDocument(() =>
      hydrateDocumentLanguage("zh"),
    );
    expect(recovered).toEqual([]);
    expect(text).toBe(ZH);
  });

  it("without it, the English first render mismatches the zh markup (#418)", async () => {
    const { recovered } = await hydrateZhDocument(async () => {});
    expect(recovered).not.toEqual([]);
  });

  it("falls back to the document's <html lang> when nothing was dehydrated", async () => {
    document.documentElement.lang = "zh";
    const { recovered, text } = await hydrateZhDocument(() =>
      hydrateDocumentLanguage(undefined),
    );
    expect(recovered).toEqual([]);
    expect(text).toBe(ZH);
  });
});

describe("w6/m103 — the shell's language", () => {
  // Regression: a navigation into a `pendingMs: 0` detail route republishes
  // the root match with its pre-`beforeLoad` context (no `language`) while the
  // session fetch is in flight; the shell must keep the active language.
  it("resolveShellLanguage falls back to the active language when root context has none", async () => {
    expect(resolveShellLanguage(undefined)).toBe("en");

    await switchLanguage("zh");
    try {
      expect(resolveShellLanguage(undefined)).toBe("zh");
    } finally {
      await i18n.changeLanguage("en");
    }

    // With context present it is authoritative, not the active instance.
    expect(resolveShellLanguage("zh")).toBe("zh");
  });
});
