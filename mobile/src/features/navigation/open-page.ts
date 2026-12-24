import { router, type Href } from "expo-router";

/**
 * Opens a page on top, unless it is the one in front. A page that is open
 * further back stays there: the native stack cannot move a page, and shows a
 * still picture of one after it tried. So it is not looked for, although the
 * screens are singular (see `app/(app)/_layout.tsx`).
 */
export function openPage(href: Href): void {
  // eslint-disable-next-line no-restricted-properties -- the one place
  router.navigate(href, { dangerouslySingular: () => undefined });
}

/** Goes to Status and closes the pages over the tabs, not only the one in front. */
export function backToStatus(): void {
  if (router.canDismiss()) router.dismissAll();
  router.replace("/");
}
