const ja: Record<string, string> = {
  "connectedAgents.title": "接続済みのエージェント",
  "connectedAgents.description":
    "あなたに代わって操作することを承認した OAuth クライアントです。失効すると、そのアクセストークンは直ちに無効になります。2026年12月24日以前の承認は、ここに表示されない場合があります。「すべて接続解除」を使うと、それらも終了します。",
  "connectedAgents.colClient": "クライアント",
  "connectedAgents.colScopes": "スコープ",
  "connectedAgents.colGranted": "付与日時",
  "connectedAgents.emptyTitle": "表示できるエージェントはありません",
  "connectedAgents.emptyBody":
    "承認したエージェントやアプリがここに表示されます。",
  "connectedAgents.errorTitle": "接続済みのエージェントを読み込めませんでした",
  "connectedAgents.errorBody":
    "問題が発生しました。しばらくしてから、もう一度お試しください。",
  "connectedAgents.revoke": "失効",
  "connectedAgents.revokeNamed": "接続済みのエージェント {name} を失効",
  "connectedAgents.revokeConfirmTitle": "「{name}」のアクセスを失効しますか？",
  "connectedAgents.revokeConfirmBody":
    "このクライアントが保持しているすべてのアクセストークンが、直ちに無効になります。再びあなたとして操作するには、再承認が必要です。",
  "connectedAgents.revokeCancel": "キャンセル",
  "connectedAgents.revokeSuccess": "「{name}」のアクセスを失効しました",
  "connectedAgents.revokeError": "「{name}」のアクセスを失効できませんでした",
  "connectedAgents.disconnectAll": "すべて接続解除",
  "connectedAgents.disconnectAllConfirmTitle":
    "すべてのエージェントとアプリの接続を解除しますか？",
  "connectedAgents.disconnectAllConfirmBody":
    "承認したすべてのエージェントとアプリが、ここに表示されていないものも含めて、直ちにアカウントへアクセスできなくなります。すべてのデバイスで、bex CLI と bex のデスクトップアプリおよびモバイルアプリからもログアウトします。API キーとブラウザーのセッションは引き続き使えます。",
  "connectedAgents.disconnectAllSuccess":
    "すべてのエージェントとアプリの接続を解除しました",
  "connectedAgents.disconnectAllError":
    "すべての接続を解除できませんでした。もう一度お試しください。",
};

export default ja;
