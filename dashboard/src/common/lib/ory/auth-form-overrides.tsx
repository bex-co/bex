import {
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
} from "react";
import type {
  OryFlowComponentOverrides,
  OryNodeInputProps,
  OrySettingsWebauthnProps,
} from "@ory/elements-react";
import { getOryComponents } from "@ory/elements-react/theme";
import { Eye, EyeOff } from "lucide-react";
import { oryHideCardLogo } from "@/common/lib/ory/config";
import {
  AuthFormRoot,
  FieldLabel,
  FormMessages,
  useFieldRefusal,
} from "@/common/lib/ory/form-refusal";
import { OryMessageContent } from "@/common/lib/ory/ory-message-content";
import {
  SECURITY_KEY_NAME,
  SECURITY_KEY_NAME_MISSING,
} from "@/common/lib/ory/ory-message-text";
import { OryToast } from "@/common/lib/ory/ory-toast";
import {
  AuthCardContent,
  AuthCardDivider,
  SettingsSsoAccounts,
  SsoButtonRows,
  SsoLinkButton,
  SsoSignInButton,
} from "@/common/lib/ory/sso-buttons";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils.ts";

const emailNodeNames = new Set(["identifier", "email", "traits.email"]);

/**
 * What a browser or password manager fills a field with (WCAG 1.3.5), for the
 * nodes Kratos sends without an `autocomplete` of their own.
 */
const autoCompleteByNodeName: Partial<Record<string, string>> = {
  identifier: "username",
  email: "email",
  "traits.name": "name",
};

/** Matches Ory Elements' default text-input chrome (theme DefaultInput). */
const textInputClassName = cn(
  "w-full rounded-forms border leading-tight antialiased transition-colors focus:ring-0 focus-visible:outline-none",
  "border-input-border-default bg-input-background-default text-input-foreground-primary",
  "focus-within:border-input-border-focus focus-visible:border-input-border-focus",
  "hover:bg-input-background-hover px-4 py-[13px] hover:border-input-border-hover",
  "placeholder:h-[20px] placeholder:text-input-foreground-tertiary",
  "disabled:border-input-border-disabled disabled:bg-input-background-disabled disabled:text-input-foreground-disabled",
);

/**
 * Password field that keeps a single `id` on the `<input>` and a distinct
 * id on the visibility toggle. Ory Elements' default uses Radix
 * PasswordToggleField, which stamps the same id on both (invalid HTML;
 * ambiguous `label[for]` / `getElementById`).
 */
export function UniqueIdPasswordInput({ inputProps }: OryNodeInputProps) {
  const { t } = useTranslations();
  const refusal = useFieldRefusal();
  const [visible, setVisible] = useState(false);
  const { id, ...rest } = inputProps;
  const toggleId = id ? `${id}-visibility` : undefined;

  return (
    <div
      className={cn(
        "flex w-full justify-stretch rounded-forms border leading-tight antialiased transition-colors",
        "border-input-border-default bg-input-background-default text-input-foreground-primary",
        "focus-within:border-input-border-focus",
        "not-focus-within:hover:border-input-border-hover hover:bg-input-background-hover",
      )}
      data-disabled={rest.disabled}
    >
      <input
        {...rest}
        {...refusal}
        id={id}
        required
        type={visible ? "text" : "password"}
        data-testid={`ory/form/node/input/${rest.name}`}
        className={
          "w-full rounded-l-forms rounded-r-none bg-transparent px-4 py-[13px] text-input-foreground-primary placeholder:h-[20px] placeholder:text-input-foreground-tertiary focus:outline-none disabled:bg-input-background-disabled disabled:text-input-foreground-disabled"
        }
      />
      <button
        type="button"
        id={toggleId}
        aria-label={t(visible ? "auth.hidePassword" : "auth.showPassword")}
        aria-controls={id}
        className="cursor-pointer bg-transparent px-2 py-[13px] text-input-foreground-primary"
        onClick={() => setVisible((v) => !v)}
      >
        {visible ? (
          <EyeOff className="size-5" aria-hidden />
        ) : (
          <Eye className="size-5" aria-hidden />
        )}
      </button>
    </div>
  );
}

/**
 * Kratos's `code` method issues 6-digit codes (its unconfigured default —
 * revisit if `selfservice.methods.code.config` ever changes the length).
 */
const OTP_LENGTH = 6;

/**
 * Pull the one-time code out of arbitrary pasted text: the first run of
 * EXACTLY six digits. Users paste anything from the bare code to the whole
 * Kratos email ("…code: 513889 or clicking …?code=513889&flow=<uuid>…");
 * exact-run matching keeps UUID fragments ("47545") and durations ("60")
 * from ever qualifying.
 */
// eslint-disable-next-line react-refresh/only-export-components -- pure helper shared with tests, not a component
export function extractOtp(text: string): string | null {
  const runs = text.match(/\d+/g) ?? [];
  return runs.find((run) => run.length === OTP_LENGTH) ?? null;
}

/**
 * Set an input's value the way a user would, so React (and react-hook-form
 * behind it) observe a real change event: through the native value setter —
 * assigning `input.value` directly is swallowed by React's value tracking —
 * followed by a bubbling `input` event.
 */
function setNativeInputValue(input: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(
    HTMLInputElement.prototype,
    "value",
  )?.set;
  if (setter) {
    setter.call(input, value);
  } else {
    input.value = value;
  }
  input.dispatchEvent(new Event("input", { bubbles: true }));
}

/** Is this element a text-entry surface other than the OTP input itself? */
function isOtherEditable(target: EventTarget | null, otp: HTMLInputElement) {
  return (
    target instanceof HTMLElement &&
    target !== otp &&
    (target instanceof HTMLInputElement ||
      target instanceof HTMLTextAreaElement ||
      target.isContentEditable)
  );
}

/**
 * One-time-code input for the verification/recovery `code` nodes: numeric
 * keypad on mobile, OS OTP autofill (`autocomplete="one-time-code"` also
 * covers a pasted or autofilled full code), and — the point — the flow
 * auto-submits the moment the last digit lands, so the user never has to
 * find the Continue button (w6/m42 onboarding follow-up).
 *
 * Submission clicks the flow's `method` submit button rather than calling
 * `form.requestSubmit()`: a real click carries the submitter's
 * `name=method value=code` pair exactly as a user click would, which the
 * Kratos flow body needs; "Resend code" renders under a different node
 * name, so the selector cannot hit it.
 */
export function OtpCodeInput({ inputProps }: OryNodeInputProps) {
  const lastAutoSubmitted = useRef<string | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);
  const refusal = useFieldRefusal();

  // Page-wide paste capture: the code entry is this page's single job, so a
  // paste ANYWHERE (input focused or not) that contains a six-digit code
  // lands in this field — sanitized to just the code, even when the user
  // copied the whole email around it — and flows through the ordinary
  // change path below, so auto-submit fires too. A paste aimed at a
  // different text-entry surface is never hijacked, and clipboard text with
  // no exact six-digit run falls through untouched.
  useEffect(() => {
    const onPaste = (event: ClipboardEvent) => {
      const input = inputRef.current;
      if (!input || input.disabled) return;
      if (isOtherEditable(event.target, input)) return;
      const code = extractOtp(event.clipboardData?.getData("text") ?? "");
      if (!code) return;
      event.preventDefault();
      setNativeInputValue(input, code);
      input.focus();
    };
    document.addEventListener("paste", onPaste);
    return () => document.removeEventListener("paste", onPaste);
  }, []);

  return (
    <input
      data-testid={`ory/form/node/input/${inputProps.name}`}
      {...inputProps}
      {...refusal}
      ref={(element: HTMLInputElement | null) => {
        inputRef.current = element;
        inputProps.ref?.(element);
      }}
      type="text"
      inputMode="numeric"
      autoComplete="one-time-code"
      pattern="[0-9]*"
      maxLength={OTP_LENGTH}
      // The code entry is this page's single job; focus it on arrival.
      // eslint-disable-next-line jsx-a11y-x/no-autofocus -- the code entry is this page's single job; focus it on arrival
      autoFocus
      className={textInputClassName}
      onChange={(event) => {
        inputProps.onChange?.(event);
        const value = event.currentTarget.value.trim();
        if (value.length !== OTP_LENGTH || !/^\d+$/.test(value)) return;
        // Guard against re-fires for the same value (re-renders, a second
        // change event from autofill) — one auto-submit per typed code.
        if (lastAutoSubmitted.current === value) return;
        lastAutoSubmitted.current = value;
        const form = event.currentTarget.form;
        // A microtask lets react-hook-form's own onChange settle before the
        // submit reads the field.
        queueMicrotask(() => {
          const submit =
            form?.querySelector<HTMLButtonElement>(
              'button[data-testid="ory/form/node/button/method"]',
            ) ??
            form?.querySelector<HTMLButtonElement>(
              'button[type="submit"][name="method"]',
            );
          if (submit && !submit.disabled) {
            submit.click();
          } else {
            form?.requestSubmit();
          }
        });
      }}
    />
  );
}

function AuthNodeInput(props: OryNodeInputProps) {
  const { inputProps } = props;
  const refusal = useFieldRefusal();

  if (inputProps.type === "password") {
    return <UniqueIdPasswordInput {...props} />;
  }

  if (inputProps.type === "hidden") {
    return (
      <input
        data-testid={`ory/form/node/input/${inputProps.name}`}
        {...inputProps}
      />
    );
  }

  const isEmail = emailNodeNames.has(inputProps.name);
  return (
    <input
      data-testid={`ory/form/node/input/${inputProps.name}`}
      {...inputProps}
      {...refusal}
      type={isEmail ? "email" : inputProps.type}
      required={isEmail ? true : undefined}
      autoComplete={
        inputProps.autoComplete || autoCompleteByNodeName[inputProps.name]
      }
      className={textInputClassName}
    />
  );
}

/** Ory's own Settings input caps its width the same way. */
const settingsInputClassName = cn(textInputClassName, "max-w-[488px]");

const ADD_SECURITY_KEY = 'button[name="webauthn_register_trigger"]';

/**
 * Enter in the name of a new security key adds the key. The browser would press
 * the form's first submit button instead, which removes a registered key: Ory's
 * "Add security key" is no submit button (w28-routine/013).
 */
function addSecurityKeyOnEnter(event: KeyboardEvent<HTMLInputElement>) {
  // Not the Enter that ends an input method's composition (229 is Safari's).
  if (event.nativeEvent.isComposing || event.keyCode === 229) return;
  if (event.key !== "Enter") return;
  event.preventDefault();
  // A held key repeats, and a browser refuses a second key while it asks for one.
  if (event.repeat) return;
  event.currentTarget.form
    ?.querySelector<HTMLButtonElement>(ADD_SECURITY_KEY)
    ?.click();
}

const OrySecurityKeys = getOryComponents().Form.WebauthnSettings;

/**
 * Ory's security key section, which refuses a new key without a name before the
 * browser asks for the key. Kratos refuses it only after, so the person would
 * touch the key for nothing (w28-routine/014). It is no `required` field: that
 * would also stop the buttons that remove a key, which submit the same form.
 */
function SecurityKeySettings({
  nameInput,
  ...props
}: OrySettingsWebauthnProps) {
  const [nameMissing, setNameMissing] = useState(false);
  const refuseWithoutName = (event: MouseEvent<HTMLElement>) => {
    const name = event.currentTarget.querySelector<HTMLInputElement>(
      `input[name="${SECURITY_KEY_NAME}"]`,
    );
    const adds = (event.target as Element).closest(ADD_SECURITY_KEY);
    if (!adds || !name || name.value.trim()) return;
    event.stopPropagation();
    setNameMissing(true);
    name.focus();
  };
  return (
    <div
      onClickCapture={refuseWithoutName}
      onInput={() => setNameMissing(false)}
    >
      <OrySecurityKeys
        {...props}
        nameInput={
          nameMissing
            ? { ...nameInput, messages: [SECURITY_KEY_NAME_MISSING] }
            : nameInput
        }
      />
    </div>
  );
}

/**
 * The Settings flow's inputs: its password field is the same localized,
 * unique-id toggle as sign-in's (w4/587), its email is shown but not editable,
 * Enter in a new security key's name adds the key, and every other node keeps
 * Ory's own input, without sign-in's email and required behaviour.
 */
function SettingsNodeInput(props: OryNodeInputProps) {
  const { inputProps } = props;
  const refusal = useFieldRefusal();
  if (inputProps.type === "password") {
    return <UniqueIdPasswordInput {...props} />;
  }
  if (inputProps.name === "traits.email") {
    return <SettingsEmailInput {...props} />;
  }
  return (
    <input
      data-testid={`ory/form/node/input/${inputProps.name}`}
      {...inputProps}
      {...refusal}
      onKeyDown={
        inputProps.name === SECURITY_KEY_NAME
          ? addSecurityKeyOnEnter
          : undefined
      }
      className={
        inputProps.type === "hidden" ? undefined : settingsInputClassName
      }
    />
  );
}

const OryCodeInput = getOryComponents().Node.CodeInput;

/** Ory's field for the authenticator's code, which says that it was refused and
 *  why, as the other fields do (w28-routine/015). */
function SettingsCodeInput(props: OryNodeInputProps) {
  const refusal = useFieldRefusal();
  return (
    <OryCodeInput {...props} inputProps={{ ...props.inputProps, ...refusal }} />
  );
}

/**
 * The account email, read-only: bex-api's settings guard refuses a changed one
 * until Kratos can confirm a new address before the switch (w7/111). It stays a
 * field of the form, because Kratos saves the profile's traits together.
 */
function SettingsEmailInput({ inputProps }: OryNodeInputProps) {
  const { t } = useTranslations();
  const hintId = useId();
  const refusal = useFieldRefusal();
  return (
    <>
      <input
        data-testid={`ory/form/node/input/${inputProps.name}`}
        {...inputProps}
        {...refusal}
        readOnly
        aria-describedby={[refusal["aria-describedby"], hintId]
          .filter(Boolean)
          .join(" ")}
        className={settingsInputClassName}
      />
      <p
        id={hintId}
        className="text-sm leading-normal text-interface-foreground-default-tertiary"
      >
        {t("auth.emailChangeOff")}
      </p>
    </>
  );
}

/**
 * The Settings flow's overrides: its inputs and security keys (above), its
 * connected accounts (`sso-buttons.tsx`), and its messages, which a refused
 * field names (`form-refusal.tsx`).
 * Ory renders a field's own messages through `Message.Content` (its default
 * label lists `node.messages` under the field: the settings guard's refusal of
 * an email change sits on `traits.email`) and the flow-level ones through
 * `Message.Toast` (its settings card toasts `ui.messages`: the guard's refusal
 * of a disconnect). Both word the guard's refusals in the dashboard's
 * language (w7/m465).
 */
// eslint-disable-next-line react-refresh/only-export-components -- Ory override map, not a component
export const orySettingsFormOverrides: OryFlowComponentOverrides = {
  Node: {
    Input: SettingsNodeInput,
    CodeInput: SettingsCodeInput,
    Label: FieldLabel,
    SsoButton: SsoLinkButton,
  },
  Form: {
    SsoSettings: SettingsSsoAccounts,
    WebauthnSettings: SecurityKeySettings,
  },
  Message: { Content: OryMessageContent, Toast: OryToast },
};

/**
 * Auth-flow component overrides: hide the redundant card logo, fix the
 * duplicate password id, restore empty-submit browser validation, and lay the
 * social sign-in buttons out as Render does, each with its logo and name
 * (w7/m468), below the e-mail form under "Or continue with" (w7/091,
 * `sso-buttons.tsx`), word bex's own flow messages (the edge's "Too many
 * attempts", w7/m1091) in the dashboard's language, and after a refused submit
 * announce the message and focus the field to correct (`form-refusal.tsx`).
 */
// eslint-disable-next-line react-refresh/only-export-components -- Ory override map, not a component
export const oryAuthFormOverrides: OryFlowComponentOverrides = {
  Card: {
    ...oryHideCardLogo.Card,
    Content: AuthCardContent,
    Divider: AuthCardDivider,
  },
  Form: {
    Root: AuthFormRoot,
    SsoRoot: SsoButtonRows,
  },
  Node: {
    Input: AuthNodeInput,
    Label: FieldLabel,
    SsoButton: SsoSignInButton,
    // Elements routes `code`/`totp_code` nodes through Node.CodeInput, NOT
    // Node.Input (input-renderer's isPinCodeInput branch) — overriding Input
    // alone never sees the OTP field.
    CodeInput: OtpCodeInput,
  },
  Message: { Root: FormMessages, Content: OryMessageContent },
};

/**
 * The forgot-password page's overrides: Ory's own recovery form without the
 * card logo, with sign-in's email field, the code field that submits itself,
 * as sign-up's and verification's do (w28-routine/001), bex's flow messages in
 * the dashboard's language (w7/m1091), and sign-in's answer to a refused submit
 * (`form-refusal.tsx`).
 */
// eslint-disable-next-line react-refresh/only-export-components -- Ory override map, not a component
export const oryRecoveryFormOverrides: OryFlowComponentOverrides = {
  ...oryHideCardLogo,
  Form: { Root: AuthFormRoot },
  Node: {
    Input: AuthNodeInput,
    Label: FieldLabel,
    CodeInput: OtpCodeInput,
  },
  Message: { Root: FormMessages, Content: OryMessageContent },
};
