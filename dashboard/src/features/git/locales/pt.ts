const ptGit: Record<string, string> = {
  "git.title": "Conectar o GitHub",
  "git.description":
    "Conecte uma conta do GitHub para fazer deploy de repositórios privados e ter push-to-deploy sem configuração em todos os repositórios instalados.",
  "git.connectedBadge": "Conectado",
  "git.disconnectedBody":
    "Conecte as contas e organizações do GitHub de onde este workspace faz deploy. Você será redirecionado ao GitHub.",
  "git.connectButton": "Conectar conta do GitHub",
  "git.connectAnotherButton": "Conectar outra conta",
  "git.installAnotherButton": "Instalar em outra conta do GitHub",
  "git.connectedAs": "Conectado como",
  "git.manageAccess": "Gerenciar o acesso aos repositórios no GitHub",
  "git.disconnectButton": "Desconectar",
  "git.disconnectConfirmTitle": "Desconectar o GitHub?",
  "git.disconnectConfirmBody":
    "Os deploys de repositórios privados e o push-to-deploy automático deixarão de funcionar até você reconectar. A instalação do app permanece no GitHub até você removê-la lá.",
  "git.cancel": "Cancelar",
  "git.unavailableTitle": "Integração com o GitHub não configurada",
  "git.unavailableBody":
    "Esta instalação do bex não tem um GitHub App configurado. Peça ao operador da sua plataforma para configurar BEX_GITHUB_APP_ID, BEX_GITHUB_APP_PRIVATE_KEY e BEX_GITHUB_APP_SLUG.",
  "git.errorTitle": "Não foi possível carregar a conexão com o GitHub",
  "git.errorBody": "Algo deu errado. Tente novamente em instantes.",
  "git.connectError": "Não foi possível iniciar a conexão com o GitHub.",
  "git.callbackErrorTitle": "A conexão com o GitHub não foi concluída",
  "git.callbackErrorExpired":
    "Esta solicitação de conexão expirou. Selecione Conectar conta do GitHub para tentar novamente.",
  "git.callbackErrorExpiredInstalled":
    "O GitHub instalou o app, mas esta solicitação de conexão expirou antes que pudesse ser vinculada. Selecione Conectar conta do GitHub e escolha essa conta para concluir a conexão.",
  "git.callbackErrorInvalid":
    "Não foi possível verificar esta solicitação de conexão. Selecione Conectar conta do GitHub para tentar novamente.",
  "git.callbackErrorLoginRequired":
    "Entre novamente no bex com um método de login que este workspace permite e selecione Conectar conta do GitHub para tentar novamente.",
  "git.callbackErrorMissing":
    "Esta instalação do GitHub ainda não está conectada a um workspace. O GitHub não consegue concluir o fluxo de instalação para uma conta que já tem o app. Selecione Conectar conta do GitHub e escolha essa conta.",
  "git.callbackErrorNoClaimable":
    "Nenhuma conta do GitHub que você administra foi encontrada. Verifique se você autorizou o usuário certo do GitHub ou instale primeiro o GitHub App do bex na conta.",
  "git.callbackErrorAmbiguous":
    "Foram encontradas várias contas do GitHub que você administra e a escolha não pôde ser registrada. Selecione Conectar conta do GitHub para começar de novo.",
  "git.claimSelectionTitle": "Escolha uma conta do GitHub para conectar",
  "git.claimSelectionBody":
    "Estas contas do GitHub têm o GitHub App do bex e você as administra. Escolha uma para conectar a este workspace ou instale o App em outra conta.",
  "git.claimSelectionEmpty":
    "Nenhuma das contas do GitHub que você administra tem o GitHub App do bex ainda. Instale-o em uma para conectá-la.",
  "git.claimSelectionGoneTitle": "Esta escolha expirou",
  "git.claimSelectionGoneBody":
    "Selecione Conectar conta do GitHub para começar de novo.",
  "git.selectClaimError": "Não foi possível conectar essa conta do GitHub.",
  "git.claimConnectedToast": "{account} está conectada a este workspace.",
  "git.callbackErrorGeneric":
    "O GitHub não conseguiu concluir a conexão. Selecione Conectar conta do GitHub para tentar novamente.",
  "git.callbackErrorInstallRequested":
    "Sua solicitação para instalar o GitHub App do bex foi enviada aos proprietários da organização. Quando um deles aprovar, conecte novamente.",
  "git.disconnectSuccess": "GitHub desconectado.",
  "git.disconnectError": "Não foi possível desconectar o GitHub.",
  "git.credentialsTrigger": "Credenciais ({count})",
  "git.credentialsMenuLabel": "Credenciais",
  "git.credentialsAccountsHeading": "Contas e organizações",
  "git.repoCount_one": "{count} repositório",
  "git.repoCount_many": "{count} de repositórios",
  "git.repoCount_other": "{count} repositórios",
  "git.openInGitHub": "Abrir no GitHub",
  "git.configureInGitHub": "Configurar no GitHub",
  "git.disconnectAccount": "Desconectar {account}",
  "git.branchNotFound":
    "Branch não encontrada neste repositório. Escolha outra branch.",
  "git.branchLookupFailed":
    "Não foi possível verificar essa branch. Tente novamente.",
};

export default ptGit;
