/** What is wrong with a form's repository, under it. What the reason is about
 *  names `id` in its `aria-describedby`. */
export function RepoError({ id, error }: { id: string; error: string | null }) {
  return error ? (
    <p id={id} role="alert" className="text-sm text-destructive">
      {error}
    </p>
  ) : null;
}
