import type { ReactNode } from "react";
import { Info } from "lucide-react";

/**
 * A plan's fixed disk said in words where a plan that grows has its size
 * input (Free: 1 GB, w4/376): New Postgres's Storage row. Its loading frame
 * draws the same note around the sentence's reserved words (w1/182).
 */
export function FixedDiskNote({ children }: { children: ReactNode }) {
  return (
    <p className="flex min-h-11 items-start gap-2 py-2.5 text-sm sm:min-h-9 sm:py-2">
      <Info
        aria-hidden
        className="text-muted-foreground mt-0.5 size-4 shrink-0"
      />
      {children}
    </p>
  );
}
