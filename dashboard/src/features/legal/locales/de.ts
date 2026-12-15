import type { TranslationEntry } from "@/i18n";

const deLegal: Record<string, TranslationEntry> = {
  "legal.termsLink": {
    message: "Bedingungen",
    description:
      "Link to the agent model usage terms, after a pricing statement",
  },
  "legal.signUpTerms": {
    message:
      "Mit der Registrierung stimmst du unseren <terms>Nutzungsbedingungen</terms> und unserer <privacy>Datenschutzerklärung</privacy> zu.",
    description:
      "Sign-up form: the line above the Sign up button, as Render's \"By signing up you agree to our terms of service and privacy policy.\"; <terms> and <privacy> wrap the links to bex.co's Terms of Service and Privacy Policy (w7/109)",
  },
};

export default deLegal;
