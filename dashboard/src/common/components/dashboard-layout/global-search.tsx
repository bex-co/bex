import { useCallback, useEffect, useRef, useState } from "react";
import { Search } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import { useIsMac } from "@/common/hooks/use-is-mac";
import { useTranslations } from "@/common/hooks/use-translations";
import { createPreloadable } from "@/common/lib/preloadable";
import { takeSearchFromURL } from "./search-from-url";

const dialogChunk = createPreloadable(() =>
  import("./global-search-dialog").then((m) => m.GlobalSearchDialog),
);
type GlobalSearchDialog = NonNullable<ReturnType<typeof dialogChunk.read>>;

/**
 * Workspace-wide command search, opened from any dashboard page or with
 * Cmd/Ctrl+K. The cmdk dialog (and its resource hooks) load only after the
 * first open (or hover/focus prefetch), keeping the persistent topbar free of
 * that weight on every chrome page. Once mounted, the dialog stays mounted so
 * cmdk's close animation is not cut by unmount-on-close. A dialog that will
 * not load (its chunk went with an older deploy) says so and leaves the page,
 * and what was typed on it, alone (w39/m4).
 */
export function GlobalSearch() {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const [Dialog, setDialog] = useState<GlobalSearchDialog | null>(null);
  // "Ctrl K" through the server render and hydration, which cannot know the
  // platform (a mismatch there was React #418 on every page, as this lives in
  // the persistent header); the Mac glyph from the next render.
  const isMac = useIsMac();

  // Where focus was when the search opened, so dismissing it can put focus
  // back (w4/291): the button for a click, whatever held focus for Cmd/Ctrl+K.
  const trigger = useRef<HTMLButtonElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const isOpen = useRef(false);
  useEffect(() => {
    isOpen.current = open;
  }, [open]);

  function rememberOpener() {
    const active = document.activeElement;
    opener.current =
      active instanceof HTMLElement && active !== document.body ? active : null;
  }

  function returnFocus() {
    // An opener that has left the page falls back to the Search button.
    const target = opener.current?.isConnected
      ? opener.current
      : trigger.current;
    opener.current = null;
    target?.focus();
  }

  // Render's `?search=api` opens the search filled in, once per page load.
  const [linkedSearch, setLinkedSearch] = useState("");

  const mountDialog = useCallback(
    (linked = "") => {
      dialogChunk.preload().then(
        (loaded) => {
          setDialog(() => loaded);
          if (!linked) return;
          setLinkedSearch(linked);
          setOpen(true);
        },
        () => {
          setOpen(false);
          toast.error(t("common.loadErrorRetry"));
        },
      );
    },
    [t],
  );

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.key.toLowerCase() === "k" && (event.metaKey || event.ctrlKey)) {
        event.preventDefault();
        if (!isOpen.current) rememberOpener();
        mountDialog();
        setOpen((value) => !value);
      }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [mountDialog]);

  useEffect(() => {
    const linked = takeSearchFromURL();
    if (!linked) return;
    rememberOpener();
    mountDialog(linked);
  }, [mountDialog]);

  function prefetchDialog() {
    // Opening it asks again, and reports.
    dialogChunk.preload().catch(() => {});
  }

  function openDialog() {
    rememberOpener();
    mountDialog();
    setOpen(true);
  }

  return (
    <>
      <Button
        ref={trigger}
        variant="ghost"
        size="sm"
        className="gap-2 px-2 text-muted-foreground hover:text-foreground sm:px-3"
        onClick={openDialog}
        onPointerEnter={prefetchDialog}
        onFocus={prefetchDialog}
        aria-label={t("common.topbarSearch")}
        // The keys are announced as a shortcut, not as part of the name, which
        // is the visible word (WCAG 2.5.3).
        aria-keyshortcuts={isMac ? "Meta+K" : "Control+K"}
      >
        <Search />
        {/* The label from `xl`: at 1024 it took the room the breadcrumbs
            needed and cut them to "storefro…". */}
        <span className="hidden xl:inline">{t("common.topbarSearch")}</span>
        <kbd
          aria-hidden="true"
          className="hidden rounded border bg-muted px-1.5 py-0.5 font-sans text-[10px] font-medium xl:inline"
        >
          {isMac ? "⌘ K" : "Ctrl K"}
        </kbd>
      </Button>
      {Dialog ? (
        <Dialog
          open={open}
          onOpenChange={setOpen}
          returnFocus={returnFocus}
          initialSearch={linkedSearch}
        />
      ) : null}
    </>
  );
}
