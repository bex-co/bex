import { useEffect, useRef, useState, type ReactNode } from "react";
import { Check, Copy, ExternalLink, Loader2, Maximize2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";

/** bex's Blueprint docs, where Render links its infrastructure-as-code page. */
const BLUEPRINT_DOCS_HREF = "https://bex.co/docs/platform/blueprints";

/** The commit snippet of Render's second step, word for word. */
const COMMIT_SNIPPET =
  'git add render.yaml\ngit commit -m "Add render.yaml"\ngit push';

/**
 * The body of Render's Create Blueprint page (`ExportBlueprint-*.js`,
 * w3/m681), shared by the page and its pending frame so the two cannot
 * drift: three numbered steps in the wide column and the Helpful Resources
 * card beside them, below them on a narrow page. The first step's sentence
 * and YAML, its buttons, and the third step's button are the caller's; the
 * rest is Render's fixed copy.
 */
export function GenerateBlueprintSteps({
  exportBody,
  exportActions,
  connectAction,
  pending = false,
}: {
  /** Step 1's body: the resource sentence and YAML, or the loading box. */
  exportBody: ReactNode;
  /** Step 1's Download render.yaml and Copy. */
  exportActions: ReactNode;
  /** Step 3's Connect a new Blueprint. */
  connectAction: ReactNode;
  /** Marks the regions the pending frame reserves. */
  pending?: boolean;
}) {
  const { t } = useTranslations();
  const region = (name: string) => ({
    "data-skeleton-region": pending ? name : undefined,
  });
  return (
    <div className="grid grid-cols-1 gap-12 @3xl:grid-cols-6">
      <ol className="space-y-2 @3xl:col-span-4" {...region("steps")}>
        <Step
          number={1}
          title={t("blueprints.generateStepDownload")}
          region={region("export")}
          description={exportBody}
        >
          {exportActions}
        </Step>
        <Step
          number={2}
          title={t("blueprints.generateStepCommit")}
          region={region("commit")}
          description={t("blueprints.generateStepCommitBody")}
        >
          <Snippet
            text={COMMIT_SNIPPET}
            className="max-w-md"
            hideLineNumbers
            hideExpandButton
          />
        </Step>
        <Step
          number={3}
          title={t("blueprints.generateStepConnect")}
          region={region("connect")}
          last
          description={
            <>
              {t("blueprints.generateStepConnectBody")}{" "}
              <a
                href={BLUEPRINT_DOCS_HREF}
                target="_blank"
                rel="noreferrer"
                className="font-medium underline underline-offset-4"
              >
                {t("blueprints.generateSeeDocs")}
              </a>
            </>
          }
        >
          {connectAction}
        </Step>
      </ol>
      <div className="@3xl:col-span-2" {...region("helpful-resources")}>
        <Card className="gap-2 py-4">
          <CardContent className="space-y-2 px-4">
            <h2 className="text-sm font-medium">
              {t("blueprints.generateHelpfulResources")}
            </h2>
            <ul>
              <li>
                <a
                  href={BLUEPRINT_DOCS_HREF}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 text-sm font-medium hover:underline"
                >
                  {t("blueprints.generateLearnBlueprints")}
                  <ExternalLink aria-hidden="true" className="size-3.5" />
                </a>
              </li>
            </ul>
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

/**
 * One numbered step: Render's vertical stepper, the number in a ring with a
 * rule down to the next step, then the title, the description and the step's
 * controls.
 */
function Step({
  number,
  title,
  description,
  children,
  region,
  last = false,
}: {
  number: number;
  title: string;
  description: ReactNode;
  children?: ReactNode;
  region: { "data-skeleton-region": string | undefined };
  last?: boolean;
}) {
  return (
    <li className="grid grid-cols-[1.75rem_minmax(0,1fr)] gap-x-4" {...region}>
      <div className="flex flex-col items-center">
        <span
          aria-hidden="true"
          className="flex size-7 shrink-0 items-center justify-center rounded-full border text-sm font-medium tabular-nums"
        >
          {number}
        </span>
        {last ? null : (
          <span aria-hidden="true" className="mt-2 w-px flex-1 bg-border" />
        )}
      </div>
      <div className={cn("min-w-0 space-y-4", last ? "pb-2" : "pb-8")}>
        <h2 className="flex min-h-7 items-center font-semibold">{title}</h2>
        <div className="space-y-4 text-sm">{description}</div>
        {children}
      </div>
    </li>
  );
}

/** Split code text into display lines without a phantom trailing blank line. */
function snippetLines(text: string): string[] {
  return text.replace(/\r?\n$/, "").split(/\r?\n/);
}

/**
 * A code snippet matching Render's `CodeSnippet` (`CodeSnippet-*.js`, w3/145):
 * wrapped lines, 1-based line numbers unless `hideLineNumbers`, an expand
 * button unless `hideExpandButton` that opens the snippet at up to 60vh in a
 * dialog, and a corner Copy button (`aria-label` Copy) whose tooltip reads
 * "Copied!" or "Failed to copy" for 2 seconds instead of toasting.
 */
export function Snippet({
  text,
  className,
  scrollClassName,
  hideLineNumbers = false,
  hideExpandButton = false,
  dialogTitle,
}: {
  text: string;
  className?: string;
  /** Scroll/height classes for the inner viewport so corner actions stay pinned. */
  scrollClassName?: string;
  /** Omit the 1-based line-number gutter (Render's `hideLineNumbers`). */
  hideLineNumbers?: boolean;
  /** Omit the expand-to-dialog button (Render's `hideExpandButton`). */
  hideExpandButton?: boolean;
  /** Heading of the expanded dialog (defaults to a generic translated title). */
  dialogTitle?: string;
}) {
  const { t } = useTranslations();
  const [expanded, setExpanded] = useState(false);
  const rightPad = hideExpandButton ? "pr-12" : "pr-24";

  return (
    <>
      <div
        data-snippet-numbered={hideLineNumbers ? undefined : "true"}
        className={cn("relative rounded-md border bg-muted/50", className)}
      >
        <div
          className={cn(
            "overflow-x-auto",
            !hideLineNumbers && "py-2",
            scrollClassName,
          )}
        >
          <SnippetCodeBody
            text={text}
            hideLineNumbers={hideLineNumbers}
            rightPadClassName={rightPad}
          />
        </div>
        <div className="absolute top-1.5 right-1.5 z-10 flex items-center gap-2">
          {hideExpandButton ? null : (
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              className="relative after:absolute after:-inset-1 after:content-['']"
              onClick={() => setExpanded(true)}
              aria-label={t("blueprints.snippetExpand")}
            >
              <Maximize2 aria-hidden="true" />
            </Button>
          )}
          <SnippetCopyButton value={text} />
        </div>
      </div>

      {hideExpandButton ? null : (
        <Dialog open={expanded} onOpenChange={setExpanded}>
          <DialogContent aria-describedby={undefined} className="sm:max-w-4xl">
            <DialogHeader>
              <DialogTitle className="font-mono text-sm">
                {dialogTitle ?? t("blueprints.snippetExpandedTitle")}
              </DialogTitle>
            </DialogHeader>
            <div
              data-snippet-expanded="true"
              className="relative rounded-md border bg-muted/50"
            >
              <div
                className={cn(
                  "max-h-[60vh] overflow-x-auto overflow-y-auto",
                  !hideLineNumbers && "py-2",
                )}
              >
                <SnippetCodeBody
                  text={text}
                  hideLineNumbers={hideLineNumbers}
                  rightPadClassName="pr-12"
                />
              </div>
              <div className="absolute top-1.5 right-1.5 z-10">
                <SnippetCopyButton value={text} />
              </div>
            </div>
          </DialogContent>
        </Dialog>
      )}
    </>
  );
}

function SnippetCodeBody({
  text,
  hideLineNumbers,
  rightPadClassName,
}: {
  text: string;
  hideLineNumbers: boolean;
  rightPadClassName: string;
}) {
  if (hideLineNumbers) {
    return (
      <pre
        className={cn(
          "p-3 font-mono text-xs leading-5 whitespace-pre-wrap break-words",
          rightPadClassName,
        )}
      >
        {text}
      </pre>
    );
  }

  const lines = snippetLines(text);
  return (
    <table className="w-full border-collapse font-mono text-xs leading-5">
      <tbody>
        {lines.map((line, index) => (
          <tr key={index} data-line={index + 1}>
            <td
              data-line-number={index + 1}
              className="sticky left-0 w-1 select-none border-r border-border bg-muted/50 px-3 py-0.5 text-right align-top tabular-nums text-muted-foreground"
            >
              {index + 1}
            </td>
            <td
              className={cn("w-full py-0.5 pl-3 align-top", rightPadClassName)}
            >
              <pre className="whitespace-pre-wrap break-words [overflow-wrap:anywhere]">
                <code>{line || "\n"}</code>
              </pre>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/**
 * Corner copy button for Render's `CodeSnippet`: `aria-label` Copy, showing a
 * tooltip reading "Copied!" or "Failed to copy" for 2 seconds with no toast.
 */
function SnippetCopyButton({ value }: { value: string }) {
  const { t } = useTranslations();
  const [status, setStatus] = useState<"idle" | "copied" | "failed">("idle");
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    },
    [],
  );

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setStatus("copied");
    } catch {
      setStatus("failed");
    }
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => setStatus("idle"), 2000);
  };

  const tooltipText =
    status === "failed"
      ? t("blueprints.snippetCopyFailed")
      : t("blueprints.generateCopiedLabel");

  return (
    <Tooltip open={status !== "idle"}>
      <TooltipTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="relative after:absolute after:-inset-1 after:content-['']"
          onClick={() => void handleCopy()}
          aria-label={t("blueprints.generateCopy")}
        >
          {status === "copied" ? (
            <Check aria-hidden="true" className="text-green-600" />
          ) : (
            <Copy aria-hidden="true" />
          )}
        </Button>
      </TooltipTrigger>
      <TooltipContent side="top" sideOffset={6}>
        {tooltipText}
      </TooltipContent>
    </Tooltip>
  );
}

/** Step 1 while the file is generated: Render's loading box, as tall as it. */
export function GeneratingBox() {
  const { t } = useTranslations();
  return (
    <div className="flex h-[8.75rem] items-center justify-center gap-2 rounded-md bg-muted/50 text-muted-foreground">
      <Loader2 aria-hidden="true" className="size-4 animate-spin" />
      {t("blueprints.generating")}
    </div>
  );
}
