import { act, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import i18n, { switchLanguage } from "@/i18n/init";
import type { ResourceActionsState } from "@/features/capabilities/hooks/use-resource-actions";
import { toResourceSnapshot } from "@/features/capabilities/lib/resource-actions";
import { ShellRefusalPanel } from "@/features/services/components/shell-refusal";
import { useShellGate } from "@/features/services/hooks/use-shell-gate";

// The caller's shell decision, as the page reads it: only the server's answer
// is faked, so the gate, its sentence and the block are the real ones. The
// suite's setup allows every shell, so its stand-in is taken out here.
vi.unmock("@/features/services/hooks/use-shell-gate");
const actions = vi.hoisted(() => ({
  current: null as unknown as ResourceActionsState,
}));
vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useServerActions: () => actions.current,
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));

const refresh = async () => {};

function answers(
  outcome: string,
  reason: string | null,
  precondition: string | null = null,
) {
  actions.current = {
    status: "ready",
    snapshot: toResourceSnapshot("tea-1", "srv-x", [
      { action: "shell", outcome, reason, precondition },
    ]),
    refresh,
  };
}

function Refused() {
  return <ShellRefusalPanel refusal={useShellGate("srv-x")} />;
}

const box = () => screen.getByTestId("web-shell-refused");
const paragraphs = () =>
  [...box().querySelectorAll("p")].map((p) => p.textContent);
const iconClass = () => box().querySelector("svg")!.getAttribute("class")!;

type Words = Record<
  "protected" | "limited" | "adminOnly" | "denied" | "unchecked" | "unreleased",
  string
>;

const WORDS: Record<string, Words> = {
  en: {
    protected: "Protected environment",
    limited: "Shell access is limited",
    adminOnly: "This action is limited to admins.",
    denied: "Your role can’t perform this action. Ask a workspace admin.",
    unchecked: "The server could not confirm this action right now. Try again.",
    unreleased:
      "The service has no running instance yet. Wait for the current deploy to go live.",
  },
  de: {
    protected: "Geschützte Umgebung",
    limited: "Shell-Zugriff ist eingeschränkt",
    adminOnly: "Diese Aktion ist Admins vorbehalten.",
    denied:
      "Deine Rolle darf diese Aktion nicht ausführen. Frag einen Workspace-Admin.",
    unchecked:
      "Der Server konnte diese Aktion gerade nicht bestätigen. Versuche es erneut.",
    unreleased:
      "Der Service hat noch keine laufende Instanz. Warte, bis das aktuelle Deployment live ist.",
  },
  es: {
    protected: "Entorno protegido",
    limited: "El acceso a shell está limitado",
    adminOnly: "Esta acción está limitada a los administradores.",
    denied:
      "Tu rol no puede realizar esta acción. Pregunta a un administrador del espacio de trabajo.",
    unchecked:
      "El servidor no pudo confirmar esta acción en este momento. Inténtalo de nuevo.",
    unreleased:
      "El servicio aún no tiene ninguna instancia en ejecución. Espera a que el despliegue actual se publique.",
  },
  ja: {
    protected: "保護された環境",
    limited: "シェルアクセスは制限されています",
    adminOnly: "この操作は管理者のみ実行できます。",
    denied:
      "あなたのロールではこの操作はできません。ワークスペースの管理者に依頼してください。",
    unchecked:
      "サーバーが現在、この操作を確認できませんでした。もう一度お試しください。",
    unreleased:
      "このサービスにはまだ実行中のインスタンスがありません。現在のデプロイが公開されるまでお待ちください。",
  },
  ko: {
    protected: "보호된 환경",
    limited: "셸 액세스가 제한되어 있습니다",
    adminOnly: "이 작업은 관리자만 할 수 있습니다.",
    denied:
      "현재 역할로는 이 작업을 수행할 수 없습니다. 워크스페이스 관리자에게 문의하세요.",
    unchecked: "서버가 지금 이 작업을 확인하지 못했습니다. 다시 시도하세요.",
    unreleased:
      "이 서비스에는 아직 실행 중인 인스턴스가 없습니다. 현재 배포가 라이브 상태가 될 때까지 기다리세요.",
  },
  pt: {
    protected: "Ambiente protegido",
    limited: "O acesso ao shell é limitado",
    adminOnly: "Esta ação é restrita a administradores.",
    denied:
      "Sua função não pode executar esta ação. Peça a um administrador do workspace.",
    unchecked:
      "O servidor não conseguiu confirmar esta ação no momento. Tente novamente.",
    unreleased:
      "O serviço ainda não tem nenhuma instância em execução. Aguarde a publicação do deploy atual.",
  },
  ru: {
    protected: "Защищённое окружение",
    limited: "Доступ к оболочке ограничен",
    adminOnly: "Это действие доступно только администраторам.",
    denied:
      "Ваша роль не позволяет выполнить это действие. Обратитесь к администратору рабочего пространства.",
    unchecked:
      "Сервер сейчас не смог подтвердить это действие. Повторите попытку.",
    unreleased:
      "У сервиса пока нет запущенного инстанса. Дождитесь, пока текущий деплой станет активным.",
  },
  zh: {
    protected: "受保护的环境",
    limited: "Shell 访问受限",
    adminOnly: "此操作仅限管理员执行。",
    denied: "你的角色无法执行此操作。请联系工作区管理员。",
    unchecked: "服务器暂时无法确认此操作。请稍后重试。",
    unreleased: "该服务尚无正在运行的实例。请等待当前部署上线。",
  },
};

afterEach(async () => {
  await act(async () => {
    await i18n.changeLanguage("en");
  });
});

// w1/253: Render's permission block puts a title over the sentence, and its
// own title and icon over a protected environment's.
describe.each(Object.entries(WORDS))("the Shell's refusal in %s", (lang, w) => {
  const read = async () => {
    await switchLanguage(lang);
    render(<Refused />);
  };

  it("titles a protected environment's, with its icon", async () => {
    answers("denied", "protected_environment_admin_required");
    await read();
    expect(paragraphs()).toEqual([w.protected, w.adminOnly]);
    expect(iconClass()).toContain("lucide-lock-keyhole");
  });

  it.each(["insufficient_permission", "missing_oauth_scope"])(
    "says access is limited for %s",
    async (reason) => {
      answers("denied", reason);
      await read();
      expect(paragraphs()).toEqual([w.limited, w.denied]);
      expect(iconClass()).not.toContain("lucide-lock-keyhole");
    },
  );

  it("says access is limited when the permission could not be checked", async () => {
    answers("unavailable", "authz_unavailable");
    await read();
    expect(paragraphs()).toEqual([w.limited, w.unchecked]);
  });

  // Not about the caller's permission, so no title claims it is.
  it("gives a service with no release its sentence alone", async () => {
    answers("allowed", null, "no_running_instance");
    await read();
    expect(box()).toHaveTextContent(w.unreleased);
    expect(box()).not.toHaveTextContent(w.limited);
    expect(box()).not.toHaveTextContent(w.protected);
  });
});
