import oryElementsCssHref from "@ory/elements-react/theme/styles.css?url";

/**
 * Ory Elements' theme stylesheet as a route `head().links` entry (`?url`,
 * served as an immutable `/_assets/*.css` file, w36/m1146 t004). Only the
 * routes that actually render Ory flow components (`/auth/login`,
 * `/auth/sign-up`, `/auth/forgot-password`, `/auth/verification`,
 * `/auth/reset-password`, `/settings`) inject it — every other page skips
 * the ~54 KiB stylesheet and the client JS entry chunk carries zero inlined
 * CSS.
 *
 * Layer order is preserved by the router's match ordering: head links are
 * emitted root match first, leaf route match last (`matches.flatMap` in
 * `@tanstack/react-router`'s headContentUtils), so this `<link rel="stylesheet">`
 * always lands after the root's `appCssHref` link and `@layer ory-elements` is
 * still declared after Tailwind's `base` — the same relative order the root
 * used to hardcode (see the order comment in `routes/__root.tsx`).
 */
export const oryThemeLink = {
  rel: "stylesheet",
  href: oryElementsCssHref,
} as const;
