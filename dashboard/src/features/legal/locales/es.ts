import type { TranslationEntry } from "@/i18n";

const esLegal: Record<string, TranslationEntry> = {
  "legal.termsLink": {
    message: "Términos",
    description:
      "Link to the agent model usage terms, after a pricing statement",
  },
  "legal.signUpTerms": {
    message:
      "Al registrarte, aceptas nuestros <terms>términos de servicio</terms> y nuestra <privacy>política de privacidad</privacy>.",
    description:
      "Sign-up form: the line above the Sign up button, as Render's \"By signing up you agree to our terms of service and privacy policy.\"; <terms> and <privacy> wrap the links to bex.co's Terms of Service and Privacy Policy (w7/109)",
  },
};

export default esLegal;
