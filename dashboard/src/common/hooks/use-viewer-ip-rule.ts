import { useEffect, useState } from "react";
import { useRootContext } from "@/common/hooks/use-root-context";
import {
  formatViewerIPDescription,
  parseViewerIPv4,
} from "@/common/lib/ip-allow-list";

/**
 * Render's IPv4-only address lookup (`api.ipify.org` publishes A records only,
 * no AAAA), so dual-stack browsers still receive the IPv4 egress address that
 * hits bex's IPv4-only tenant edge (`*.onbex.co`, w4/759).
 */
export const VIEWER_IPV4_URL = "https://api.ipify.org";

export interface ViewerIPRule {
  address: string;
  description: string;
}

type IdentityTraits = { email?: string; name?: string };

/**
 * Looks up the viewer's public IPv4 address on mount (when `enabled`) and pairs
 * it with Render's signed-in user description (`name (email)` or `email`) for
 * `IPAllowListEditor`'s "Use my IP address" button (w4/759). Silently returns
 * `null` when disabled, still loading, offline, blocked, or non-IPv4.
 */
export function useViewerIPRule(enabled: boolean): ViewerIPRule | null {
  const { session } = useRootContext();
  const [address, setAddress] = useState<string | null>(null);

  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    void (async () => {
      try {
        const response = await fetch(VIEWER_IPV4_URL, {
          signal: controller.signal,
        });
        if (!response.ok) return;
        const parsed = parseViewerIPv4(await response.text());
        if (!controller.signal.aborted && parsed) {
          setAddress(parsed);
        }
      } catch {
        // Offline, aborted, or blocked: omit the shortcut rather than fail the editor.
      }
    })();
    return () => {
      controller.abort();
    };
  }, [enabled]);

  if (!enabled || !address) return null;
  const traits = session?.identity?.traits as IdentityTraits | undefined;
  return {
    address,
    description: formatViewerIPDescription(traits),
  };
}
