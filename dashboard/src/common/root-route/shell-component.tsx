import { Scripts } from "@tanstack/react-router";
import { I18nextProvider } from "react-i18next";
import { EntryReloadScript } from "@/common/components/document/entry-reload-script";
import { GoogleAnalytics } from "@/common/components/document/google-analytics";
import { ReaderScrollScript } from "@/common/components/document/reader-scroll-script";
import { ThemeScript } from "@/common/components/document/theme-script";
import { useRootContext } from "@/common/hooks/use-root-context";
import { DashboardHeadContent } from "@/common/lib/document-head";
import { getActiveI18n, preloadLanguageCatalog } from "@/i18n/request-scope";
import { resolveShellLanguage } from "@/i18n/shell-language";

export function ShellComponent({
  children,
}: {
  children: React.ReactNode;
}): React.ReactNode {
  // `language` is typed always-present but is transiently `undefined` while a
  // navigation's root `beforeLoad` is in flight — `resolveShellLanguage`
  // covers that window (see its doc).
  const { language } = useRootContext();
  const shellLanguage = resolveShellLanguage(language);
  // A non-default language's catalog is its own immutable chunk, which the
  // router's `hydrate()` loads before React's first client render; the server
  // has the browser fetch it beside the entry chunk, instead of inlining the
  // catalog into every uncacheable HTML response (w36/m1147). A no-op on the
  // client and for the default language, whose catalog is in the entry.
  preloadLanguageCatalog(shellLanguage);

  // The provider reaches the root error and not-found pages too, which render
  // in place of the root component and so outside `RootProvider`'s own.
  return (
    <I18nextProvider i18n={getActiveI18n()}>
      <html lang={shellLanguage} suppressHydrationWarning>
        <head>
          <EntryReloadScript />
          <ReaderScrollScript />
          <ThemeScript />
          <DashboardHeadContent />
          <GoogleAnalytics />
        </head>
        <body className="font-sans antialiased [overflow-wrap:anywhere] selection:bg-[rgba(79,184,178,0.24)]">
          {children}
          <Scripts />
        </body>
      </html>
    </I18nextProvider>
  );
}
