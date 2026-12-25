const koSSHKeys: Record<string, string> = {
  "sshKeys.title": "SSH 공개 키",
  "sshKeys.description":
    "내 계정에 등록된 공개 키입니다. 비공개 키는 기기 밖으로 나가지 않습니다.",
  "sshKeys.add": "SSH 키 추가",
  "sshKeys.addTitle": "SSH 공개 키 추가",
  "sshKeys.addDescription":
    "OpenSSH 공개 키 하나를 붙여넣으세요. 저장할 때 주석은 제거됩니다.",
  "sshKeys.name": "이름",
  "sshKeys.publicKey": "공개 키",
  "sshKeys.invalid":
    "지원되는 OpenSSH 공개 키 하나를 입력하세요(RSA는 2048비트 이상이어야 합니다).",
  "sshKeys.cancel": "취소",
  "sshKeys.save": "키 추가",
  "sshKeys.fingerprint": "지문",
  "sshKeys.created": "생성일",
  "sshKeys.actions": "작업",
  "sshKeys.emptyTitle": "SSH 키 없음",
  "sshKeys.emptyBody": "실행 중인 서비스에 연결하기 전에 공개 키를 추가하세요.",
  "sshKeys.errorTitle": "SSH 키를 불러오지 못했습니다",
  "sshKeys.errorBody":
    "다시 시도하세요. 접근이 거부되면 워크스페이스 관리자에게 문의하세요.",
  "sshKeys.createSuccess": "{name} 추가됨",
  "sshKeys.createError":
    "이 SSH 키를 추가하지 못했습니다. 형식을 확인하고 2048비트 이상의 RSA 또는 그보다 강력한 키를 사용하세요.",
  "sshKeys.duplicateError": "이미 등록된 공개 키입니다",
  "sshKeys.delete": "삭제",
  "sshKeys.deleteNamed": "SSH 키 {name} 삭제",
  "sshKeys.deleteTitle": "'{name}' 키를 삭제할까요?",
  "sshKeys.deleteBody": "이 키를 사용하는 새 SSH 연결은 즉시 거부됩니다.",
  "sshKeys.deleteSuccess": "{name} 삭제됨",
  "sshKeys.deleteError": "이 SSH 키를 삭제하지 못했습니다",
  "sshKeys.gateTitle": "연결하려면 SSH 키를 추가하세요",
  "sshKeys.gateBody":
    "이 연결은 본인의 키를 사용하는 SSH로 이루어집니다. 공개 키를 한 번 추가한 뒤 다시 돌아와 연결하세요.",
  "sshKeys.gateAddKey": "SSH 키 추가",
};

export default koSSHKeys;
