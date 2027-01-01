import {
  useEffectEvent,
  useLayoutEffect,
  useRef,
  type ComponentProps,
  type RefObject,
} from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  controlAfter,
  firstControl,
  focusedControl,
  isDrawn,
  useFocusNext,
} from "@/common/hooks/use-focus-next";

/** The element whose children are a list's rows. */
type RowsRef = RefObject<HTMLElement | null>;

/** The rows on the screen: a page that draws a table and cards shows one. */
function rowsIn(lists: readonly RowsRef[]): HTMLElement[] {
  const shown = lists.find(({ current }) => current && isDrawn(current));
  return [...(shown?.current?.children ?? [])] as HTMLElement[];
}

/** A row's first control, or the row itself when it holds none. */
function rowControl(row: HTMLElement): HTMLElement {
  const control = firstControl(row);
  if (control) return control;
  row.tabIndex = -1;
  return row;
}

/**
 * The Load more under a list read in pages. It is off while it reads and goes
 * with the last page, so it takes the keyboard to the first of the rows that
 * came (w3-routine/343). When none came, or the read failed, the keyboard
 * stays on it, or goes on to the control after it once it has gone.
 * `yarn lint` refuses a Load more of a list's own.
 */
export function LoadMore({
  list,
  loading,
  onLoad,
  loadingLabel,
  children,
  ...props
}: Omit<
  ComponentProps<typeof Button>,
  "ref" | "onClick" | "disabled" | "loading"
> & {
  /** Where the rows are. None for a list that keeps its reader's place, such
   *  as a log: the keyboard then stays on the button. */
  list?: RowsRef | readonly RowsRef[];
  loading: boolean;
  onLoad: () => unknown;
  /** The button's words while it reads, when they change. */
  loadingLabel?: string;
}) {
  const ref = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  const carryFocus = useEffectEvent(() => {
    const button = ref.current;
    if (!button || button !== focusedControl()) return;
    const lists = list ? [list].flat() : [];
    const before = rowsIn(lists);
    const last = before.at(-1);
    const after = controlAfter(button);
    focusNext(() => {
      if (button.isConnected && button.disabled) return null;
      // A browser that left the focus on the button while it was off.
      if (button === document.activeElement) button.blur();
      const rows = rowsIn(lists);
      // Counted on from the last row, since a refresh can add one above.
      const came = rows[last ? rows.indexOf(last) + 1 : 0];
      if (came) return rowControl(came);
      return button.isConnected ? button : after();
    });
  });
  // As it turns off, before the browser takes the focus from it. Not on the
  // press: a list that also reads on as it scrolls starts without one.
  useLayoutEffect(() => {
    if (loading) carryFocus();
  }, [loading]);
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      {...props}
      ref={ref}
      disabled={loading}
      onClick={() => void onLoad()}
    >
      {loading ? <Loader2 aria-hidden="true" className="animate-spin" /> : null}
      {loading ? (loadingLabel ?? children) : children}
    </Button>
  );
}
