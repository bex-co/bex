import type { ReactNode } from "react";
import {
  SupportLink,
  type SupportLinkProps,
} from "@/common/components/support-link";
import { withNodes } from "@/common/lib/i18n-placeholder";

/** A message's words around its `{support}` link, in whatever order the
 *  language puts them. */
export function withSupport(
  translate: (values: Record<string, string>) => string,
  link: SupportLinkProps = {},
): ReactNode[] {
  return withNodes({ support: <SupportLink {...link} /> }, translate);
}
