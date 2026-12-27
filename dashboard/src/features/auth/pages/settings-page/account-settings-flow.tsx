import { useEffect } from "react";
import type { SettingsFlow } from "@ory/client-fetch";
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
import { clearStoredOryFlow } from "@/common/hooks/use-ory-flow";
import { ACCOUNT_TWO_FACTOR_HASH } from "@/features/auth/lib/account-security";
import { settingsTransientPayload } from "@/features/auth/lib/settings-transient-payload";

const SettingsSection = getOryComponents().Card.SettingsSection;

function AccountSettingsSection(
  props: OryCardSettingsSectionProps & { "data-testid"?: string },
) {
  const anchor =
    props["data-testid"] === "ory/screen/settings/group/totp"
      ? { id: ACCOUNT_TWO_FACTOR_HASH }
      : {};
  return <SettingsSection {...props} {...anchor} />;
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
        onSuccess={onSuccess}
      />
    </SessionProvider>
  );
}
