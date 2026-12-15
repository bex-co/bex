import type { TranslationEntry } from "@/i18n";

const zhLegal: Record<string, TranslationEntry> = {
  "legal.termsLink": {
    message: "条款",
    description:
      "Link to the agent model usage terms, after a pricing statement",
  },
  "legal.signUpTerms": {
    message:
      "注册即表示你同意我们的<terms>服务条款</terms>和<privacy>隐私政策</privacy>。",
    description:
      "Sign-up form: the line above the Sign up button, as Render's \"By signing up you agree to our terms of service and privacy policy.\"; <terms> and <privacy> wrap the links to bex.co's Terms of Service and Privacy Policy (w7/109)",
  },
};

export default zhLegal;
