const ptSSHKeys: Record<string, string> = {
  "sshKeys.title": "Chaves públicas SSH",
  "sshKeys.description":
    "Chaves públicas registradas na sua identidade. As chaves privadas nunca saem do seu dispositivo.",
  "sshKeys.add": "Adicionar chave SSH",
  "sshKeys.addTitle": "Adicionar chave pública SSH",
  "sshKeys.addDescription":
    "Cole uma chave pública OpenSSH. Os comentários são removidos ao salvar.",
  "sshKeys.name": "Nome",
  "sshKeys.publicKey": "Chave pública",
  "sshKeys.invalid":
    "Informe uma chave pública OpenSSH compatível (RSA deve ter pelo menos 2048 bits).",
  "sshKeys.cancel": "Cancelar",
  "sshKeys.save": "Adicionar chave",
  "sshKeys.fingerprint": "Fingerprint",
  "sshKeys.created": "Criada em",
  "sshKeys.actions": "Ações",
  "sshKeys.emptyTitle": "Nenhuma chave SSH",
  "sshKeys.emptyBody":
    "Adicione uma chave pública antes de se conectar a um serviço em execução.",
  "sshKeys.errorTitle": "Não foi possível carregar as chaves SSH",
  "sshKeys.errorBody":
    "Tente novamente ou peça a um administrador do workspace se o acesso for negado.",
  "sshKeys.createSuccess": "{name} adicionada",
  "sshKeys.createError":
    "Não foi possível adicionar esta chave SSH. Verifique o formato e use RSA de 2048 bits ou mais forte.",
  "sshKeys.duplicateError": "Esta chave pública já está registrada",
  "sshKeys.delete": "Excluir",
  "sshKeys.deleteNamed": "Excluir chave SSH {name}",
  "sshKeys.deleteTitle": "Excluir {name}?",
  "sshKeys.deleteBody":
    "Novas conexões SSH que usarem esta chave serão rejeitadas imediatamente.",
  "sshKeys.deleteSuccess": "{name} excluída",
  "sshKeys.deleteError": "Não foi possível excluir esta chave SSH",
  "sshKeys.gateTitle": "Adicione uma chave SSH para se conectar",
  "sshKeys.gateBody":
    "A conexão é feita por SSH com a sua própria chave. Adicione sua chave pública uma vez e depois volte para se conectar.",
  "sshKeys.gateAddKey": "Adicionar chave SSH",
};

export default ptSSHKeys;
