/**
 * The Link control's split button (`LinkChoiceButton`), shared with the
 * loading row that reserves it (`EnvGroupsListSkeleton`, w1/210).
 *
 * The face's words wrap inside it rather than widen its row, as the
 * Environment save button's do (w1/m700). A phone leaves a group's row less
 * than "Vincular, refazer o build e fazer deploy" needs, and the row used to
 * push the page sideways (w1/213). Each size's height stays its floor, so a
 * face on one line keeps the button's height.
 */
export const LINK_CHOICE_FACE_CLASS =
  "h-auto min-w-0 flex-1 rounded-r-none whitespace-normal";
export const LINK_CHOICE_FACE_SIZE_CLASS = {
  sm: "min-h-8 py-1",
  default: "min-h-9 py-1.5",
} as const;
/** The face's words, left-aligned when they wrap. */
export const LINK_CHOICE_LABEL_CLASS = "text-left leading-snug";
/** The menu button beside the face, as tall as the face. */
export const LINK_CHOICE_TRIGGER_CLASS = "h-auto rounded-l-none px-2";
