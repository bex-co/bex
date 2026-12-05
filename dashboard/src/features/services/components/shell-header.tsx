import type { ReactNode } from "react";
import { Terminal } from "lucide-react";
import {
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * The Shell's header, as Render's (`useSSHAddress`, docs/render-artifacts/
 * shell-page.md § The header): "Web Shell" over one line, above the terminal
 * (w1/198). It opens the card that holds the terminal. The page passes the
 * line; the loading frames pass `ShellLinePending`, as Render's frame does.
 * It imports no xterm.js and no query, so the frames can draw it.
 */
export function ShellHeader({ children }: { children: ReactNode }) {
  const { t } = useTranslations();
  return (
    <CardHeader>
      <CardTitle className="flex items-center gap-2">
        <Terminal className="size-4" />
        {t("services.shellWebTitle")}
      </CardTitle>
      <CardDescription>{children}</CardDescription>
    </CardHeader>
  );
}

/**
 * Render's placeholder for the line (`h-4 w-96 max-w-full`) while what it
 * says is unknown: one 20 px line, as tall as the command's. Its width is
 * the line's, up to 384 px, so it never widens the header's grid on a phone.
 */
export function ShellLinePending() {
  return (
    <div data-shell-line="pending" className="flex h-5 items-center">
      <Skeleton className="h-4 w-full max-w-96" />
    </div>
  );
}
