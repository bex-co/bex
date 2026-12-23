import { MailtoLink } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import { supportMailto } from "@/common/lib/support";

export interface SupportLinkProps {
  sentence?: boolean;
  subject?: string;
  body?: string;
}

/**
 * "contact support" as a link to bex's support contact (w2/m1124), as Render
 * links its own on every line that tells the reader to contact support. A
 * message carries it as a `{support}` placeholder filled through `withNodes`.
 * `sentence` is the form for a message that opens a sentence with it ("Contact
 * support."); a language that has no case words both the same. `subject` and
 * `body` open the mail already written. The server's HTML has no address
 * (`MailtoLink`).
 */
export function SupportLink({
  sentence = false,
  subject,
  body,
}: SupportLinkProps) {
  const { t } = useTranslations();
  return (
    <MailtoLink
      href={supportMailto({ subject, body })}
      className="font-medium underline underline-offset-2"
    >
      {sentence
        ? t("common.contactSupportSentence")
        : t("common.contactSupport")}
    </MailtoLink>
  );
}
