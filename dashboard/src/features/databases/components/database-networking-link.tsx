import { Link } from "@tanstack/react-router";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * The link in "External traffic not allowed. Add IP addresses in the
 * Networking section.", which the header's Connect and Info's Connections card
 * both say, as Render's do. The IP rules are on Info's Networking card, which
 * Render links as `#networking` too (w6/m1096), and a read replica's are its
 * Postgres's: `databaseId` is that Postgres.
 */
export function DatabaseNetworkingLink({ databaseId }: { databaseId: string }) {
  const { t } = useTranslations();
  return (
    <Link
      to="/databases/$databaseId/info"
      params={{ databaseId }}
      hash="networking"
      className="text-foreground underline underline-offset-2"
    >
      {t("databases.networkingTitle")}
    </Link>
  );
}
