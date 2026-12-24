import { useRootContext } from "@/common/hooks/use-root-context";

/** The signed-in account's Kratos identity id, or null when signed out. */
export function useAccountId(): string | null {
  const { session } = useRootContext();
  return session?.identity?.id ?? null;
}
