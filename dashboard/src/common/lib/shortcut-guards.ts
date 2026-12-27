/** Where a key is typed text, so no single-key shortcut may take it. */
export const TYPING =
  'input, textarea, select, [contenteditable]:not([contenteditable="false"]), [role="textbox"], [role="combobox"], [role="searchbox"]';

/** A modal open over the page, wherever focus has gone. */
export const OPEN_MODAL =
  '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"]';
