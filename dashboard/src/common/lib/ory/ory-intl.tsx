import { useContext, type ReactNode } from "react";
import { IntlContext, IntlProvider } from "react-intl";
import { OryLocales } from "@ory/elements-react";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Ory Elements' own catalog in the page's language, for a Kratos message drawn
 * outside an Ory flow component. Inside one, that component's provider stays.
 */
export function OryIntl({ children }: { children: ReactNode }) {
  const existingIntl = useContext(IntlContext);
  const { i18n } = useTranslations();
  if (existingIntl) return children;

  const locale = i18n.language || "en";
  const messages = (OryLocales as Record<string, Record<string, string>>)[
    locale
  ];
  return (
    <IntlProvider
      locale={locale}
      defaultLocale="en"
      messages={messages ?? OryLocales.en}
    >
      {children}
    </IntlProvider>
  );
}
