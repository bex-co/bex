import { useCallback, useRef, type MouseEvent, type RefObject } from "react";
import { controlAfter, useFocusNext } from "@/common/hooks/use-focus-next";
import {
  useResourceMoveController,
  type ResourceMoveController,
} from "@/features/projects/hooks/use-resource-move-controller";
import {
  resourceSelectionKey,
  type ResourceRow,
} from "@/features/projects/types";

export interface RowMove extends ResourceMoveController {
  /** Goes on the button of the row's menu. */
  menuButton: {
    ref: RefObject<HTMLButtonElement | null>;
    "data-row-button": string;
  };
  /** Goes on what holds the panel, and hears each press in it. */
  onPress: (press: Pick<MouseEvent, "detail">) => void;
}

/**
 * A row menu's Move controller. The menu's button is off while the move runs,
 * and the row can leave its list, so the menu cannot give the focus back to it
 * (w3-routine/352). After a move pressed by keyboard the focus is on the row's
 * button, in the section the row is in now, or on the control after the row
 * when the page no longer has it. A move pressed by mouse leaves the focus
 * alone: it would scroll the page to the row.
 */
export function useRowMove(
  row: Pick<ResourceRow, "kind" | "id">,
  onClosePanel?: () => void,
): RowMove {
  const ref = useRef<HTMLButtonElement>(null);
  const byKeyboard = useRef(false);
  const focusButton = useFocusNext();
  const focusSuccessor = useFocusNext();
  const key = resourceSelectionKey(row);

  const onStart = useCallback(() => {
    const button = ref.current;
    if (!button || !byKeyboard.current) return;
    const after = controlAfter(button);
    // The button is on again a moment before the lists are drawn anew, so the
    // row can still go once its button has the focus.
    focusButton(() => (button.isConnected ? button : null));
    focusSuccessor(() =>
      button.isConnected
        ? null
        : (document.querySelector<HTMLElement>(`[data-row-button="${key}"]`) ??
          after()),
    );
  }, [focusButton, focusSuccessor, key]);

  return {
    ...useResourceMoveController({ onClosePanel, onStart }),
    menuButton: { ref, "data-row-button": key },
    // A press by keyboard or a screen reader has no click count.
    onPress: ({ detail }) => {
      byKeyboard.current = detail === 0;
    },
  };
}
