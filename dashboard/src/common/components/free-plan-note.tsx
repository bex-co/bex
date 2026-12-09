/**
 * The resource-specific limitations shown when its Free plan is selected.
 */
export function FreePlanNote({ note }: { note: string }) {
  return <p className="text-muted-foreground text-sm">{note}</p>;
}
