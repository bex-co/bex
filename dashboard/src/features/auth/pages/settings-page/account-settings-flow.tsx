import { useEffect } from "react";
import { FlowType, type SettingsFlow } from "@ory/client-fetch";
import { Settings, getOryComponents } from "@ory/elements-react/theme";
import { SessionProvider } from "@ory/elements-react/client";
import type {
  OryCardSettingsSectionProps,
  OryFlowComponentOverrides,
  OrySuccessHandler,
} from "@ory/elements-react";
import {
  KRATOS_PUBLIC_URL,
  useOryConfig,
  oryHideSettingsPageHeader,
} from "@/common/lib/ory/config";
import { orySettingsFormOverrides } from "@/common/lib/ory/auth-form-overrides";
import { clearStoredOryFlow, storeOryFlow } from "@/common/hooks/use-ory-flow";
import { purposeOf } from "@/common/lib/ory/flow-submit";
import { ACCOUNT_SETTINGS_PATH } from "@/common/lib/account-settings-anchors";
import { ACCOUNT_TWO_FACTOR_HASH } from "@/features/auth/lib/account-security";
import { settingsTransientPayload } from "@/features/auth/lib/settings-transient-payload";
import { useFocusAfterSave } from "@/features/auth/pages/settings-page/use-focus-after-save";

const SettingsSection = getOryComponents().Card.SettingsSection;

function AccountSettingsSection({
  "data-testid": testId = "",
  onSubmit,
  ...props
}: OryCardSettingsSectionProps & { "data-testid"?: string }) {
  const { ref, noteSubmit } = useFocusAfterSave(testId);
  // Ory's section hands these to its form.
  const form = {
    ref,
    "data-testid": testId,
    id:
      testId === "ory/screen/settings/group/totp"
        ? ACCOUNT_TWO_FACTOR_HASH
        : undefined,
  };
  return (
    <SettingsSection
      {...props}
      {...form}
      onSubmit={(event) => {
        noteSubmit(event);
        onSubmit(event);
      }}
    />
  );
}

const settingsComponents: OryFlowComponentOverrides = {
  ...oryHideSettingsPageHeader,
  ...orySettingsFormOverrides,
  Card: { SettingsSection: AccountSettingsSection },
};

/**
 * Kratos's settings flow as Ory Elements renders it (profile, password,
 * second factors, connected accounts). An unlink names its provider in the
 * flow's transient payload, so bex-api's settings guard refuses only
 * disconnecting Google (w7/085).
 *
 * After a reset, Kratos sends the browser on to what the sign-in was for, an
 * app's request or a page, when the flow has saved something. That is for the new
 * password alone: any other Save stays here.
 */
export function AccountSettingsFlow({
  flow,
  onSuccess,
}: {
  flow: SettingsFlow;
  onSuccess?: OrySuccessHandler;
}) {
  const oryConfig = useOryConfig();
  // A flow that has reported its Save is not resumed. Kratos gives a flow's
  // last message with every read, so after a later Save that was lost, the
  // refresh that checks on it (ory-toast.tsx) would say "Your changes have been
  // saved!" about the earlier one.
  useEffect(() => {
    if (flow.state === "success") clearStoredOryFlow("settings");
  }, [flow]);
  // The next Save still goes on that flow, so it is resumed again once Kratos
  // has answered: what it says then is about this Save. Ory calls this before it
  // follows Kratos to the page that shows it.
  const resumeFlow: OrySuccessHandler = async (event) => {
    if (event.flowType !== FlowType.Settings) return onSuccess?.(event);
    const { login_challenge, next } = purposeOf(flow);
    // An ordinary visit's flow comes back to this page.
    const forReset =
      login_challenge ?? (next !== ACCOUNT_SETTINGS_PATH && next);
    const goesOn = forReset && event.method === "password";
    if (goesOn) clearStoredOryFlow("settings");
    else storeOryFlow("settings", event.flow.id);
    await onSuccess?.(event);
    if (!forReset || goesOn) return;
    window.location.reload();
    await new Promise(() => {}); // Ory would follow Kratos to it.
  };
  return (
    // Without baseUrl, SessionProvider guesses the Ory SDK URL as this app's
    // own origin — but Kratos lives on its own host, so its whoami would
    // 404/500 against the dashboard itself.
    <SessionProvider baseUrl={KRATOS_PUBLIC_URL}>
      <Settings
        className="account-settings-flow"
        flow={flow}
        config={oryConfig}
        components={settingsComponents}
        transientPayload={settingsTransientPayload}
        onSuccess={resumeFlow}
      />
    </SessionProvider>
  );
}
