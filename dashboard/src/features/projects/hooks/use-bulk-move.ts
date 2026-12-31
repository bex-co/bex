import { useRef } from "react";
import { focusAfterPress } from "@/common/hooks/use-focus-next";
import {
  useResourceMoveController,
  type ResourceMoveController,
} from "@/features/projects/hooks/use-resource-move-controller";
import type { ResourceSelection } from "@/features/projects/hooks/use-resource-selection";
import { resourceSelectionKey } from "@/features/projects/types";

export interface UseBulkMoveOptions {
  onClosePanel?: () => void;
}

/**
 * The selection toolbar's Move controller, shared by a project environment's
 * section and the Overview's ungrouped list (w2/m814). Wraps
 * `useResourceMoveController` so rows that move or ungroup leave the selection
 * while refused rows stay selected for a one-click retry.
 *
 * Once nothing is left selected the toolbar's Move stays off, so after a press
 * by keyboard the focus goes on to the control after it (w3-routine/354).
 */
export function useBulkMove(
  selection: ResourceSelection,
  options?: UseBulkMoveOptions,
): ResourceMoveController {
  const focusNext = useRef<ReturnType<typeof focusAfterPress>>(null);
  return useResourceMoveController({
    onClosePanel: options?.onClosePanel,
    onStart: () => {
      focusNext.current = focusAfterPress();
    },
    onMoved: (moved) => {
      const keys = new Set(moved.map(resourceSelectionKey));
      selection.deselect(keys);
      if ([...selection.selected].every((key) => keys.has(key))) {
        focusNext.current?.();
      }
    },
  });
}
