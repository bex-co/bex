import type { ComponentProps } from "react";
import { Button } from "@/common/components/ui/button";
import { useFocusNext, type FindControl } from "@/common/hooks/use-focus-next";

/**
 * Clears a list's or a chart's filters. It goes, or turns off, with the filters
 * it clears, so it takes the keyboard to the `first` filter control
 * (w3-routine/343). `yarn lint` refuses a clear button without a next control.
 */
export function ClearFilters({
  first,
  onClear,
  ...props
}: Omit<ComponentProps<typeof Button>, "onClick"> & {
  first: FindControl;
  onClear: () => unknown;
}) {
  const focusNext = useFocusNext();
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      {...props}
      onClick={(event) => {
        const button = event.currentTarget;
        void onClear();
        // It stays while a list still has nothing to show, or a page that
        // keeps its filters in the address is on its way.
        focusNext(() =>
          button.isConnected && !button.disabled ? null : first(),
        );
      }}
    />
  );
}
