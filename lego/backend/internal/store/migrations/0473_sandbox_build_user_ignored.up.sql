-- w3-routine/m765: Render ignores a custom image's USER ("All commands you
-- execute in a sandbox start as root", render.com/docs/sandboxes-creating
-- § Image runtime behavior). Nothing sets a sandbox Pod's user, so the
-- container runtime takes the stored image's: the import now writes the image
-- with its config's User emptied. A build imported before that may still name
-- one, and the first sandbox created from it writes a second image without it.
-- This says which builds name an image with no USER, so a create asks the
-- registry about an older build once and never about a newer one.
ALTER TABLE sandbox_builds
    ADD COLUMN IF NOT EXISTS user_ignored boolean NOT NULL DEFAULT false;
