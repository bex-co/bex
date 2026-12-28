import type { ComponentType } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { IntlProvider } from "react-intl";
import type { UiText } from "@ory/client-fetch";
import {
  OryLocales,
  type OryMessageContentProps,
  type OryToastProps,
} from "@ory/elements-react";
import i18n, { ensureLanguage } from "@/i18n/init";
import {
  oryAuthFormOverrides,
  oryRecoveryFormOverrides,
  orySettingsFormOverrides,
} from "../auth-form-overrides";
import { SECURITY_KEY_NAME_MISSING } from "../ory-message-text";
import { SUBMIT_THROTTLED_MESSAGE_ID } from "../submit-throttle";

vi.mock("sonner", () => ({ toast: { dismiss: vi.fn() } }));

/** What bex-api's settings guard sends Kratos for an email change
 * (lego/backend/internal/settingsguard): attached to `traits.email`. */
const EMAIL_REFUSED: UiText = {
  id: 4100001,
  type: "error",
  text: "Your email address can't be changed at the moment.",
  context: {},
};

/** ...and for an unlink: a flow-level message, which the settings flow toasts. */
const UNLINK_REFUSED: UiText = {
  id: 4100002,
  type: "error",
  text: "You can't disconnect your Google account while you belong to a workspace that requires Google login. Leave these workspaces first: Acme, Beta.",
  context: { workspaces: ["Acme", "Beta"] },
};

// The settings flow's own overrides, which the page passes to Ory's
// <Settings>: Ory's label renders a field's messages through Message.Content,
// and its settings card toasts the flow's through Message.Toast.
const Content = orySettingsFormOverrides.Message!
  .Content as ComponentType<OryMessageContentProps>;
const Toast = orySettingsFormOverrides.Message!
  .Toast as ComponentType<OryToastProps>;

function inOry(ui: React.ReactElement, locale = "en") {
  return render(
    <IntlProvider
      locale={locale}
      defaultLocale="en"
      messages={OryLocales[locale as keyof typeof OryLocales]}
    >
      {ui}
    </IntlProvider>,
  );
}

afterEach(async () => {
  await i18n.changeLanguage("en");
});

// w7/m465: Kratos leaves the 41xxxxx ids to web hooks, so Ory Elements has no
// translation for the guard's refusals and would show its English text in
// every language.
describe("the settings guard's refusals in account settings (w7/m465)", () => {
  it("words the email-change refusal under the field", () => {
    inOry(<Content message={EMAIL_REFUSED} />);

    const message = screen.getByTestId("ory/message/4100001");
    expect(message).toHaveTextContent(
      "Your email address can't be changed at the moment.",
    );
    // Ory's own error styling, as its default message has.
    expect(message).toHaveClass(
      "leading-normal",
      "text-interface-foreground-validation-danger",
    );
  });

  it("words the disconnect refusal in the settings flow's toast", () => {
    inOry(<Toast id="t1" message={UNLINK_REFUSED} />);

    const toast = screen.getByTestId("ory/message/4100002");
    expect(toast).toHaveTextContent("Could not update settings");
    expect(toast).toHaveTextContent(
      "You can't disconnect your Google account while you belong to a workspace that requires Google login. Leave these workspaces first: Acme and Beta.",
    );
  });

  it("words both in the member's language, with the list in its own form", async () => {
    await ensureLanguage("de");
    await i18n.changeLanguage("de");
    const { unmount } = inOry(<Content message={EMAIL_REFUSED} />, "de");
    expect(screen.getByTestId("ory/message/4100001")).toHaveTextContent(
      "Deine E-Mail-Adresse kann derzeit nicht geändert werden.",
    );
    unmount();

    await i18n.changeLanguage("zh");
    inOry(<Toast id="t1" message={UNLINK_REFUSED} />, "zh");
    expect(screen.getByTestId("ory/message/4100002")).toHaveTextContent(
      "你属于要求使用 Google 登录的工作区，因此无法断开你的 Google 账号。请先离开这些工作区：Acme和Beta。",
    );
  });

  it("words the refusal to link a provider before the email is verified", async () => {
    const LINK_REFUSED: UiText = {
      id: 4100004,
      type: "error",
      text: "Verify your email address before you connect another way to sign in.",
      context: {},
    };
    const { unmount } = inOry(<Toast id="t1" message={LINK_REFUSED} />);
    expect(screen.getByTestId("ory/message/4100004")).toHaveTextContent(
      LINK_REFUSED.text,
    );
    unmount();

    await i18n.changeLanguage("zh");
    inOry(<Toast id="t1" message={LINK_REFUSED} />, "zh");
    expect(screen.getByTestId("ory/message/4100004")).toHaveTextContent(
      "请先验证你的邮箱地址，再关联其他登录方式。",
    );
  });

  it("keeps the server's text for a refusal that names no workspace", () => {
    inOry(<Content message={{ ...UNLINK_REFUSED, context: {} }} />);
    expect(screen.getByTestId("ory/message/4100002")).toHaveTextContent(
      UNLINK_REFUSED.text,
    );
  });

  it("leaves every other message to Ory's own catalog", async () => {
    await i18n.changeLanguage("zh");
    inOry(
      <Content
        message={{
          id: 1050001,
          type: "success",
          text: "Your changes have been saved!",
        }}
      />,
      "zh",
    );
    const message = screen.getByTestId("ory/message/1050001");
    expect(message).toHaveTextContent(
      OryLocales.zh["identities.messages.1050001"],
    );
    expect(message).toHaveClass("text-interface-foreground-validation-success");
  });
});

// w28-routine/014: Kratos names the field in `context.property`, and Ory's
// catalog has a word for some fields only.
describe("Kratos's refusal of an empty field Ory has no word for", () => {
  const LANGUAGES = ["en", "de", "es", "ja", "ko", "pt", "ru", "zh"] as const;

  async function refusalIn(lang: (typeof LANGUAGES)[number], message: UiText) {
    await ensureLanguage(lang);
    await i18n.changeLanguage(lang);
    const { unmount } = inOry(<Content message={message} />, lang);
    const words = screen.getByTestId("ory/message/4000002").textContent;
    unmount();
    return words;
  }

  it.each(LANGUAGES)(
    "calls a security key's name what its label does, in %s",
    async (lang) => {
      const label = OryLocales[lang]["identities.messages.1050013"];
      const words = await refusalIn(lang, SECURITY_KEY_NAME_MISSING);
      expect(words!.toLowerCase()).toContain(label.toLowerCase());
    },
  );

  it.each(["totp_code", "lookup_secret"])(
    "calls %s a code, in every dashboard language",
    async (property) => {
      for (const lang of LANGUAGES) {
        const words = await refusalIn(lang, {
          id: 4000002,
          type: "error",
          text: `Property ${property} is missing.`,
          context: { property },
        });
        expect(words).toBe(
          OryLocales[lang]["identities.messages.4000002"].replace(
            "{property}",
            OryLocales[lang]["property.code"],
          ),
        );
      }
    },
  );
});

// w7/m1091: the edge's refusal of a self-service submit past its budget
// reaches the form as bex's message 4100003 (submit-throttle.ts). Ory knows no
// such id and would show the English text in every language, so the sign-in,
// sign-up, verification (oryAuthFormOverrides) and forgot-password
// (oryRecoveryFormOverrides) forms word it themselves.
describe("the edge's 'Too many attempts' on the auth forms (w7/m1091)", () => {
  const THROTTLED: UiText = {
    id: SUBMIT_THROTTLED_MESSAGE_ID,
    type: "error",
    text: "Too many attempts. Please try again in a few minutes.",
  };
  const RENDER_WORDS: Record<string, string> = {
    en: "Too many attempts. Please try again in a few minutes.",
    de: "Zu viele Versuche. Bitte versuche es in ein paar Minuten erneut.",
    es: "Demasiados intentos. Vuelve a intentarlo en unos minutos.",
    ja: "試行回数が多すぎます。数分後にもう一度お試しください。",
    ko: "시도 횟수가 너무 많습니다. 몇 분 후에 다시 시도하세요.",
    pt: "Muitas tentativas. Tente novamente em alguns minutos.",
    ru: "Слишком много попыток. Повторите попытку через несколько минут.",
    zh: "尝试次数过多。请几分钟后再试。",
  };

  it.each([
    ["sign-in, sign-up and verification", oryAuthFormOverrides],
    ["forgot-password", oryRecoveryFormOverrides],
  ])(
    "the %s forms show it in every dashboard language",
    async (_, overrides) => {
      const AuthContent = overrides.Message!
        .Content as ComponentType<OryMessageContentProps>;
      for (const [lang, words] of Object.entries(RENDER_WORDS)) {
        await ensureLanguage(lang);
        await i18n.changeLanguage(lang);
        const locale = lang in OryLocales ? lang : "en";
        const { unmount } = inOry(<AuthContent message={THROTTLED} />, locale);
        const message = screen.getByTestId(
          `ory/message/${SUBMIT_THROTTLED_MESSAGE_ID}`,
        );
        expect(message).toHaveTextContent(words);
        expect(message).toHaveClass(
          "text-interface-foreground-validation-danger",
        );
        unmount();
      }
    },
  );

  it("leaves Kratos's own refusals on those forms to Ory's catalog", async () => {
    await i18n.changeLanguage("de");
    const AuthContent = oryAuthFormOverrides.Message!
      .Content as ComponentType<OryMessageContentProps>;
    inOry(
      <AuthContent
        message={{
          id: 4000006,
          type: "error",
          text: "The provided credentials are invalid.",
        }}
      />,
      "de",
    );
    expect(screen.getByTestId("ory/message/4000006")).toHaveTextContent(
      OryLocales.de["identities.messages.4000006"],
    );
  });
});
