import { useRef, type ComponentProps } from "react";
import { ArrowDown, ArrowUp } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { focusAfterPress, isTabStop } from "@/common/hooks/use-focus-next";

/**
 * A row's Move up and Move down, each off at its end of the list. The one that
 * takes the row there stays off, so the keyboard goes on to the other one
 * (w3-routine/361).
 */
export function MoveButtons({
  index,
  count,
  disabled = false,
  up,
  down,
  onMove,
  tooltip = false,
  size = "icon-sm",
  className,
}: {
  /** The row's place in the list, from 0. */
  index: number;
  /** How many rows the list has. */
  count: number;
  /** Both are off: the caller may not move the row, or it is on its way. */
  disabled?: boolean;
  /** The accessible names. */
  up: string;
  down: string;
  /** Moves the row by one place; a promise settles once it is there. */
  onMove: (by: -1 | 1) => void | Promise<void>;
  /** Shows the names as tooltips too. */
  tooltip?: boolean;
} & Pick<ComponentProps<typeof Button>, "size" | "className">) {
  const upRef = useRef<HTMLButtonElement>(null);
  const downRef = useRef<HTMLButtonElement>(null);

  async function move(by: -1 | 1) {
    const focusNext = focusAfterPress();
    await onMove(by);
    // In the middle of the list the pressed one is on again.
    const [pressed, other] = by < 0 ? [upRef, downRef] : [downRef, upRef];
    focusNext(() =>
      [pressed.current, other.current].find(
        (arrow) => arrow && isTabStop(arrow),
      ),
    );
  }

  const shared = { type: "button", variant: "ghost", size, className } as const;
  return (
    <>
      <Button
        {...shared}
        ref={upRef}
        aria-label={up}
        title={tooltip ? up : undefined}
        disabled={disabled || index === 0}
        onClick={() => void move(-1)}
      >
        <ArrowUp />
      </Button>
      <Button
        {...shared}
        ref={downRef}
        aria-label={down}
        title={tooltip ? down : undefined}
        disabled={disabled || index === count - 1}
        onClick={() => void move(1)}
      >
        <ArrowDown />
      </Button>
    </>
  );
}
