// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import { useEffect, useId, useRef, useState } from "react";
import { Link, useSearch } from "@tanstack/react-router";
import type { UiText } from "@ory/client-fetch";
import { Eye, EyeOff } from "lucide-react";
import { EmailText } from "@/common/components/email-address";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useRootContext } from "@/common/hooks/use-root-context";
import { useTranslations } from "@/common/hooks/use-translations";
import { focusRefusedField } from "@/common/lib/focus-refused-field";
import { OryIntl } from "@/common/lib/ory/ory-intl";
import { OryMessageContent } from "@/common/lib/ory/ory-message-content";
import { sessionTimeMs } from "@/common/server-fn/session";
import { AuthPageShell } from "@/features/auth/components/auth-page-shell";
import { sessionTraitEmail } from "../../lib/email-verification";
import {
  afterPasswordSetup,
  keepOAuthContinue,
  leaveOAuthContinueToTab,
  passwordSetupExpired,
} from "../../lib/password-setup";
import { confirmEmailAgain, setPassword } from "../../lib/set-password";

/**
 * The last step of an email sign-up (`/setup/password`, ADR075 D8): the emailed
 * code created the account and signed this browser in, and the person chooses
 * the password they will sign in with. `PasswordSetupGate` brings them back
 * here from every app page until they have, on a reload or a later visit.
 *
 * Kratos takes a password only from a session signed in within the hour. After
 * that the page offers a new emailed code, account recovery's, which leads to
 * the password as well.
 *
 * Leaving is a full page load: the next page starts from the finished session,
 * and a sign-in the CLI or an agent began is answered by the server.
 */
export default function PasswordSetupPage() {
  const { t } = useTranslations();
  const search = useSearch({ from: "/setup/password" });
  const { session } = useRootContext();
  const email = sessionTraitEmail(session) ?? "";
  const [expired, setExpired] = useState(() =>
    passwordSetupExpired(sessionTimeMs(session?.authenticated_at), Date.now()),
  );
  // The person may leave for a password manager, and a phone end the browser.
  useEffect(() => keepOAuthContinue(session?.id), [session?.id]);

  return (
    <AuthPageShell
      title={t("onboarding.passwordSetupTitle")}
      subtitle={t(
        expired
          ? "onboarding.passwordSetupExpired"
          : "onboarding.passwordSetupSubtitle",
      )}
      note={<EmailText>{email}</EmailText>}
    >
      <Card>
        <CardContent>
          {expired ? (
            <ConfirmEmailAgain email={email} />
          ) : (
            <PasswordForm
              email={email}
              onDone={() =>
                window.location.assign(
                  afterPasswordSetup(search.next, session?.id),
                )
              }
              onExpired={() => setExpired(true)}
            />
          )}
        </CardContent>
      </Card>
      <p className="text-sm text-muted-foreground">
        {t("auth.verificationWrongAccount")}{" "}
        <Link
          to="/auth/logout"
          onClick={leaveOAuthContinueToTab}
          className="font-medium text-foreground underline-offset-4 hover:underline"
        >
          {t("auth.verificationSignOut")}
        </Link>
      </p>
    </AuthPageShell>
  );
}

function PasswordForm({
  email,
  onDone,
  onExpired,
}: {
  email: string;
  onDone: () => void;
  onExpired: () => void;
}) {
  const { t } = useTranslations();
  const id = useId();
  const hydrated = useIsHydrated();
  // Read at the submit, so what was typed or filled in before the page was
  // hydrated counts.
  const field = useRef<HTMLInputElement>(null);
  const focusedAtSubmit = useRef<Element | null>(null);
  const [visible, setVisible] = useState(false);
  const [saving, setSaving] = useState(false);
  // undefined: no refusal; null: one Kratos gave no reason for.
  const [refusal, setRefusal] = useState<UiText | null>();
  useEffect(() => {
    if (refusal !== undefined)
      focusRefusedField(field.current, focusedAtSubmit.current);
  }, [refusal]);

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (saving) return;
    focusedAtSubmit.current = document.activeElement;
    setSaving(true);
    setRefusal(undefined);
    const result = await setPassword(email, field.current?.value ?? "");
    // Done keeps the button busy while the next page loads.
    if (result.status === "done") return onDone();
    setSaving(false);
    if (result.status === "expired") onExpired();
    else setRefusal(result.message);
  }

  return (
    <form className="space-y-6" onSubmit={(event) => void submit(event)}>
      {/* Names the account for password managers. */}
      <input
        type="email"
        autoComplete="username"
        value={email}
        readOnly
        hidden
      />
      <div className="space-y-2">
        <Label htmlFor={id}>{t("orySettings.passwordLabel")}</Label>
        <div className="relative">
          <Input
            id={id}
            ref={field}
            type={visible ? "text" : "password"}
            autoComplete="new-password"
            required
            // The password is this page's single job.
            autoFocus
            className="pr-10"
            aria-invalid={refusal !== undefined}
            aria-describedby={refusal === undefined ? undefined : `${id}-error`}
          />
          <button
            type="button"
            aria-label={t(visible ? "auth.hidePassword" : "auth.showPassword")}
            aria-controls={id}
            className="absolute inset-y-0 right-0 flex w-10 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            onClick={() => setVisible((v) => !v)}
          >
            {visible ? (
              <EyeOff className="size-4" aria-hidden />
            ) : (
              <Eye className="size-4" aria-hidden />
            )}
          </button>
        </div>
        {refusal === undefined ? null : (
          <p
            id={`${id}-error`}
            role="alert"
            className="text-sm text-destructive"
          >
            {refusal ? (
              <OryIntl>
                <OryMessageContent message={refusal} />
              </OryIntl>
            ) : (
              t("onboarding.passwordSetupFailed")
            )}
          </p>
        )}
      </div>
      {/* Until the page is hydrated the browser itself would submit this form,
          so the button waits, and no field has a name to be sent by. */}
      <Button type="submit" className="w-full" disabled={saving || !hydrated}>
        {t("onboarding.passwordSetupSubmit")}
      </Button>
    </form>
  );
}

function ConfirmEmailAgain({ email }: { email: string }) {
  const { t } = useTranslations();
  const [sending, setSending] = useState(false);
  const [failed, setFailed] = useState(false);

  async function send() {
    setSending(true);
    setFailed(false);
    try {
      await confirmEmailAgain(email);
      window.location.assign("/auth/forgot-password");
    } catch {
      setSending(false);
      setFailed(true);
    }
  }

  return (
    <div className="space-y-2">
      <Button
        type="button"
        className="w-full"
        disabled={sending}
        onClick={() => void send()}
      >
        {t("onboarding.passwordSetupSendCode")}
      </Button>
      {failed ? (
        <p role="alert" className="text-sm text-destructive">
          {t("onboarding.passwordSetupSendCodeFailed")}
        </p>
      ) : null}
    </div>
  );
}
