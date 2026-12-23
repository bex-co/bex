import type { ComponentProps } from "react";
import { useIsHydrated } from "@/common/hooks/use-is-hydrated";
import { cn } from "@/common/lib/utils/utils";

// Cloudflare's Email Address Obfuscation rewrites every address in a page's
// text and every mailto link's href, then adds a decoder script among the
// elements React hydrates. The script policy refuses that decoder (it carries
// no nonce), and React meets an element it never rendered (#418) and renders
// the page again (w6/341). The edge leaves every other attribute alone, so the
// server's HTML carries an address only in one of those, and the render after
// hydration writes it as the text or link it is. A client navigation renders
// hydrated from the start.

/** A link to a `mailto:` address. The server's HTML has it with no href. */
export function MailtoLink({ href, children, ...props }: ComponentProps<"a">) {
  const hydrated = useIsHydrated();
  return (
    <a {...props} href={hydrated ? href : undefined}>
      {children}
    </a>
  );
}

/** Text that is or may hold an email address. Until hydration, CSS draws it
 *  from an attribute, so it shows and takes its room from the first paint. */
export function EmailText({
  children,
  className,
  ...props
}: Omit<ComponentProps<"span">, "children"> & { children: string }) {
  const hydrated = useIsHydrated();
  return hydrated ? (
    <span {...props} className={className}>
      {children}
    </span>
  ) : (
    <span
      {...props}
      data-email={children}
      className={cn(className, "before:content-[attr(data-email)]")}
    />
  );
}
