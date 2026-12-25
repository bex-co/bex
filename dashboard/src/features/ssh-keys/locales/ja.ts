const jaSSHKeys: Record<string, string> = {
  "sshKeys.title": "SSH 公開鍵",
  "sshKeys.description":
    "あなたのアイデンティティに登録された公開鍵です。秘密鍵がお使いのデバイスの外に出ることはありません。",
  "sshKeys.add": "SSH キーを追加",
  "sshKeys.addTitle": "SSH 公開鍵を追加",
  "sshKeys.addDescription":
    "OpenSSH 形式の公開鍵を 1 つ貼り付けてください。コメントは保存時に削除されます。",
  "sshKeys.name": "名前",
  "sshKeys.publicKey": "公開鍵",
  "sshKeys.invalid":
    "サポートされている OpenSSH 公開鍵を 1 つ入力してください（RSA は 2048 ビット以上が必要です）。",
  "sshKeys.cancel": "キャンセル",
  "sshKeys.save": "キーを追加",
  "sshKeys.fingerprint": "フィンガープリント",
  "sshKeys.created": "作成日",
  "sshKeys.actions": "操作",
  "sshKeys.emptyTitle": "SSH キーがありません",
  "sshKeys.emptyBody":
    "実行中のサービスに接続する前に、公開鍵を追加してください。",
  "sshKeys.errorTitle": "SSH キーを読み込めませんでした",
  "sshKeys.errorBody":
    "もう一度お試しください。アクセスが拒否される場合は、ワークスペースの管理者に確認してください。",
  "sshKeys.createSuccess": "{name} を追加しました",
  "sshKeys.createError":
    "この SSH キーを追加できませんでした。形式を確認し、2048 ビット以上の RSA または同等以上の強度の鍵を使用してください。",
  "sshKeys.duplicateError": "この公開鍵はすでに登録されています",
  "sshKeys.delete": "削除",
  "sshKeys.deleteNamed": "SSH キー {name} を削除",
  "sshKeys.deleteTitle": "{name} を削除しますか？",
  "sshKeys.deleteBody":
    "このキーを使用する新しい SSH 接続は、ただちに拒否されます。",
  "sshKeys.deleteSuccess": "{name} を削除しました",
  "sshKeys.deleteError": "この SSH キーを削除できませんでした",
  "sshKeys.gateTitle": "接続するには SSH キーを追加してください",
  "sshKeys.gateBody":
    "この接続は、お客様自身のキーを使用した SSH で行われます。公開鍵を一度追加してから、戻って接続してください。",
  "sshKeys.gateAddKey": "SSH キーを追加",
};

export default jaSSHKeys;
