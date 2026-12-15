import type { TranslationEntry } from "@/i18n";

const ruLegal: Record<string, TranslationEntry> = {
  "legal.termsLink": {
    message: "Условия",
    description:
      "Link to the agent model usage terms, after a pricing statement",
  },
  "legal.signUpTerms": {
    message:
      "Регистрируясь, вы соглашаетесь с нашими <terms>условиями обслуживания</terms> и <privacy>политикой конфиденциальности</privacy>.",
    description:
      "Sign-up form: the line above the Sign up button, as Render's \"By signing up you agree to our terms of service and privacy policy.\"; <terms> and <privacy> wrap the links to bex.co's Terms of Service and Privacy Policy (w7/109)",
  },
};

export default ruLegal;
