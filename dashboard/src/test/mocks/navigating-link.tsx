import type { ComponentProps } from "react";
import { PlainLink } from "@/test/mocks/router-link";

/**
 * A `Link` for a `vi.mock("@tanstack/react-router")`: a PlainLink that navigates as the router's does: a plain click calls
 * `navigate` with where it leads, and a modified one is left to the browser.
 */
export function linkThrough(navigate: (target: object) => void) {
  return function NavigatingLink({
    onClick,
    ...link
  }: ComponentProps<typeof PlainLink>) {
    return (
      <PlainLink
        {...link}
        onClick={(event) => {
          onClick?.(event);
          if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
            return;
          event.preventDefault();
          navigate({ to: link.to, params: link.params, hash: link.hash });
        }}
      />
    );
  };
}
