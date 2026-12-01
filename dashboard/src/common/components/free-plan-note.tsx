/**
 * Render's note on a Free plan, under a plan list where Free is the plan (its
 * plan picker's `freePlanNotice`, render.com/docs/free): what Free does not
 * include, in the words of the resource's own note — a web service's and a
 * Postgres database's (w4/m727) and a Key Value instance's (w4/m726).
 */
export function FreePlanNote({ note }: { note: string }) {
  return <p className="text-muted-foreground text-sm">{note}</p>;
}
