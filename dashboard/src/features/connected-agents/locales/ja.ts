import type { TranslationEntry } from "@/i18n";

const ja: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "接続済みのエージェント",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      "あなたに代わって操作することを承認した OAuth クライアントです。失効すると、そのアクセストークンは直ちに無効になります。2026年12月24日以前の承認は、ここに表示されない場合があります。「すべて接続解除」を使うと、それらも終了します。",
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "クライアント",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "スコープ",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "付与日時",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "表示できるエージェントはありません",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "承認したエージェントやアプリがここに表示されます。",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "接続済みのエージェントを読み込めませんでした",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "問題が発生しました。しばらくしてから、もう一度お試しください。",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "失効",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "接続済みのエージェント {name} を失効",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: "「{name}」のアクセスを失効しますか？",
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "このクライアントが保持しているすべてのアクセストークンが、直ちに無効になります。再びあなたとして操作するには、再承認が必要です。",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "キャンセル",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: "「{name}」のアクセスを失効しました",
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: "「{name}」のアクセスを失効できませんでした",
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "すべて接続解除",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "すべてのエージェントとアプリの接続を解除しますか？",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "承認したすべてのエージェントとアプリが、ここに表示されていないものも含めて、直ちにアカウントへアクセスできなくなります。すべてのデバイスで、bex CLI と bex のデスクトップアプリおよびモバイルアプリからもログアウトします。API キーとブラウザーのセッションは引き続き使えます。",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "すべてのエージェントとアプリの接続を解除しました",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "すべての接続を解除できませんでした。もう一度お試しください。",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default ja;
