/** Takes the customer to a field: in the middle of the page, clear of the
 *  pinned action bar, and with the focus. */
export function goToField(field: HTMLElement | null) {
  field?.scrollIntoView?.({ block: "center" });
  field?.focus({ preventScroll: true });
}
