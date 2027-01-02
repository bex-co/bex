import { useEffect, type RefObject } from "react";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";

/**
 * Gives the field a page opens on the focus. The server's HTML has it disabled
 * until React has hydrated, so its native autofocus cannot land there. A
 * visitor who has focused something else by then stays where they are.
 */
export function useFocusOnceHydrated(
  field: RefObject<HTMLElement | null>,
  opensOnIt = true,
) {
  const hydrated = useIsHydrated();
  useEffect(() => {
    if (opensOnIt && hydrated && document.activeElement === document.body) {
      field.current?.focus({ preventScroll: true });
    }
  }, [field, opensOnIt, hydrated]);
}
