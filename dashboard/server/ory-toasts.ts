import type { Plugin } from "vite";
import { ORY_DIST_MODULE } from "./ory-locales";

const ORY_SONNER = "\0bex:ory-sonner";

/**
 * Ory Elements' settings card raises its messages with `toast` and renders a
 * `<Toaster />` of its own beside them, with no prop to leave it out. With a
 * sonner of Ory's own, the message's Close button does nothing: `OryToast`
 * dismisses in the dashboard's. With the dashboard's, both Toasters show every
 * toast on the page.
 *
 * So what Ory imports as `sonner` is the dashboard's `toast` and an empty
 * Toaster, whichever version yarn gives Ory, and its messages land in the
 * app-wide `<AppToaster />`. `yarn dev` bundles dependencies without the
 * config's plugins, hence `optimizeDeps`.
 */
export function oryToasts(): Plugin {
  const redirect = {
    name: "bex:ory-toasts",
    resolveId(source: string, importer: string | undefined) {
      return source === "sonner" && importer && ORY_DIST_MODULE.test(importer)
        ? ORY_SONNER
        : null;
    },
    load(id: string) {
      return id === ORY_SONNER
        ? 'export { toast } from "sonner";\nexport const Toaster = () => null;\n'
        : null;
    },
  };
  return {
    ...redirect,
    enforce: "pre",
    config: () => ({
      optimizeDeps: { rolldownOptions: { plugins: [redirect] } },
    }),
  };
}
