import type { TranslationEntry } from "@/i18n";

const koLegal: Record<string, TranslationEntry> = {
  "legal.termsLink": {
    message: "약관",
    description:
      "Link to the agent model usage terms, after a pricing statement",
  },
  "legal.signUpTerms": {
    message:
      "가입하면 <terms>서비스 약관</terms> 및 <privacy>개인정보 처리방침</privacy>에 동의하게 됩니다.",
    description:
      "Sign-up form: the line above the Sign up button, as Render's \"By signing up you agree to our terms of service and privacy policy.\"; <terms> and <privacy> wrap the links to bex.co's Terms of Service and Privacy Policy (w7/109)",
  },
};

export default koLegal;
