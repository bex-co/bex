import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { useSignOutTo } from "@/common/hooks/use-sign-out";

/** useSignOutTo for the buttons that let another account take over. They need
 * the page's script: until it runs they are disabled, so that no tap is lost. */
export function useSwitchAccount(url: string | undefined) {
  const { signOut, signingOut } = useSignOutTo(url);
  const hydrated = useIsHydrated();
  return { signOut, signingOut, disabled: signingOut || !hydrated };
}
