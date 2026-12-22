import { useRouter } from "@tanstack/react-router";
import { GA_INIT_SCRIPT, gaMeasurementId } from "@/common/lib/google-analytics";

// GA4 for the "bex dashboard" web stream (VITE_GA_MEASUREMENT_ID). Unset loads nothing.
const GA_ID = gaMeasurementId(import.meta.env.VITE_GA_MEASUREMENT_ID);

export function GoogleAnalytics(): React.ReactNode {
  // Both scripts are in the server's HTML, so each needs the document's nonce.
  const nonce = useRouter().options.ssr?.nonce;
  if (!GA_ID) return null;
  return (
    <>
      <script
        async
        nonce={nonce}
        src={`https://www.googletagmanager.com/gtag/js?id=${GA_ID}`}
      />
      <script
        nonce={nonce}
        dangerouslySetInnerHTML={{ __html: GA_INIT_SCRIPT }}
      />
    </>
  );
}
