import { useMemo } from "react";
import { useRootContext } from "@/common/hooks/use-root-context";

/** The signed-in account's Kratos identity id, or null when signed out. */
export function useAccountId(): string | null {
  const { session } = useRootContext();
  return session?.identity?.id ?? null;
}

/** The signed-in account, and the id of the Kratos session it is signed in
 *  with, which its next sign-in replaces. */
export interface SignIn {
  account: string;
  session: string;
}

/** The current sign-in, the same object for as long as it lasts, or null when
 *  signed out. */
export function useSignIn(): SignIn | null {
  const account = useAccountId();
  const session = useRootContext().session?.id ?? null;
  return useMemo(
    () => (account === null || session === null ? null : { account, session }),
    [account, session],
  );
}
