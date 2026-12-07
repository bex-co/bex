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
 */
export function useBulkMove(
  selection: ResourceSelection,
  options?: UseBulkMoveOptions,
): ResourceMoveController {
  return useResourceMoveController({
    onClosePanel: options?.onClosePanel,
    onMoved: (moved) => {
      selection.deselect(new Set(moved.map(resourceSelectionKey)));
    },
  });
}
