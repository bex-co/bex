import { createLocalSetting } from "@/features/logs/lib/local-setting";

/**
 * Whether this browser has dismissed "It's time to set up two-factor
 * authentication" (w1/259), kept as Render keeps its
 * `render-required-2fa-dismissed`: closing either 2FA dialog, or following it
 * to settings, writes it, and signing out forgets it, as Render's storage
 * clear does. The dialog for the workspace in use ignores it.
 */
const dismissal = createLocalSetting<"1" | "">(
  "bex-required-2fa-dismissed",
  "",
  (raw) => (raw === "1" ? "1" : ""),
);

export function useTwoFactorSetupDismissed(): boolean {
  return dismissal.useValue() === "1";
}

export function dismissTwoFactorSetup(): void {
  dismissal.write("1");
}

export function forgetTwoFactorSetupDismissal(): void {
  dismissal.write("");
}
