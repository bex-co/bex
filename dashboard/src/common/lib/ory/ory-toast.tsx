import { useContext } from "react";
import { IntlContext, IntlProvider, useIntl } from "react-intl";
import { XIcon } from "lucide-react";
import { toast } from "sonner";
import {
  OryLocales,
  messageTestId,
  type OryToastProps,
} from "@ory/elements-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useOryMessageText } from "@/common/lib/ory/ory-message-text";
import { cn } from "@/common/lib/utils/utils.ts";

/**
 * Replaces Ory's `DefaultToast` (settings flow messages, e.g. "Settings
 * updated" after a recovery or password change).
 *
 * Ory's toast is styled with `.ory-elements .bg-interface-…` selectors, but
 * sonner portals it into the app-wide `<AppToaster />` — outside any
 * `.ory-elements` or `<IntlProvider>` ancestor — so none of those rules match
 * and `useIntl()` would throw without the provider this toast brings itself.
 * Bringing it here rather than around the Toaster keeps `react-intl` and
 * `OryLocales` off non-Ory pages, and the toast stays translated after its
 * page is left while it is still open. Copy and test ids mirror Ory's
 * original; the message itself goes through `useOryMessageText`, so a
 * flow-level refusal of the settings guard (disconnecting a sign-in provider,
 * w7/m465) reads in the dashboard's language.
 */
export function OryToast(props: OryToastProps) {
  const existingIntl = useContext(IntlContext);
  const { i18n: i18next } = useTranslations();

  if (existingIntl) {
    return <OryToastBody {...props} />;
  }

  const locale = i18next.language || "en";
  const messages = (OryLocales as Record<string, Record<string, string>>)[
    locale
  ];

  return (
    <IntlProvider
      locale={locale}
      defaultLocale="en"
      messages={messages ?? OryLocales.en}
    >
      <OryToastBody {...props} />
    </IntlProvider>
  );
}

function OryToastBody({ message, id }: OryToastProps) {
  const intl = useIntl();
  const text = useOryMessageText(message);
  const title =
    message.type === "error"
      ? intl.formatMessage({
          id: "settings.messages.toast-title.error",
          defaultMessage: "Could not update settings",
        })
      : intl.formatMessage({
          id: "settings.messages.toast-title.success",
          defaultMessage: "Settings updated",
        });

  return (
    <div
      className="flex w-full flex-col gap-1 rounded-md border bg-popover px-4 py-3 text-sm text-popover-foreground shadow-lg sm:w-[356px]"
      {...messageTestId(message)}
    >
      <div className="flex items-center justify-between gap-2">
        <p
          className={cn("font-medium", {
            "text-emerald-600 dark:text-emerald-400":
              message.type === "success",
            "text-destructive": message.type === "error",
          })}
        >
          {title}
        </p>
        <button
          type="button"
          data-testid={`ory/message/${message.id}.close`}
          aria-label={intl.formatMessage({
            id: "settings.messages.toast-close",
            defaultMessage: "Close",
          })}
          className="cursor-pointer text-muted-foreground hover:text-foreground"
          onClick={() => toast.dismiss(id)}
        >
          <XIcon className="size-4" />
        </button>
      </div>
      <p className="text-muted-foreground">{text}</p>
    </div>
  );
}
