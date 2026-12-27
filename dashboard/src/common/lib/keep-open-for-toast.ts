/**
 * For a dialog's or sheet's `onInteractOutside`: a toast shows over it, so a
 * press on one, such as its ×, does not close what is open below.
 */
export function keepOpenForToast(event: Event): void {
  if (
    event.target instanceof Element &&
    event.target.closest("[data-sonner-toaster]")
  ) {
    event.preventDefault();
  }
}
