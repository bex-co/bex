const ptRegistryCredentials: Record<string, string> = {
  "registryCredentials.title": "Credenciais de registro",
  "registryCredentials.description":
    "Credenciais para registros de imagens externos privados (Docker Hub, GHCR, GitLab Container Registry, ECR etc.), para que um serviço com imagem existente possa fazer pull deles.",
  "registryCredentials.colName": "Nome",
  "registryCredentials.rowCount_one": "{count} linha no total",
  "registryCredentials.rowCount_many": "{count} linhas no total",
  "registryCredentials.rowCount_other": "{count} linhas no total",
  "registryCredentials.colCreatedBy": "Criada por",
  "registryCredentials.colCreated": "Criada",
  "registryCredentials.colRegistry": "Registro",
  "registryCredentials.colUpdated": "Atualizada",
  "registryCredentials.actions": "Ações de {name}",
  "registryCredentials.remove": "Remover",
  "registryCredentials.removeTitle": "Remover credencial",
  "registryCredentials.removeBody":
    "Tem certeza de que deseja remover {name} das suas credenciais de registro?",
  "registryCredentials.removeWarning":
    "Você não poderá mais usá-la para acessar imagens privadas. Isso não pode ser desfeito.",
  "registryCredentials.removeConfirm": "Remover credencial",
  "registryCredentials.removeSuccess": "{name} removida com sucesso",
  "registryCredentials.removeError": "Não foi possível remover {name}",
  "registryCredentials.replaceTitle": "Substituir e remover credencial",
  "registryCredentials.replaceBody_one":
    "Esta credencial é usada por {count} serviço. Mova-o para outra credencial antes de removê-la.",
  "registryCredentials.replaceBody_many":
    "Esta credencial é usada por {count} serviços. Mova-os para outra credencial antes de removê-la.",
  "registryCredentials.replaceBody_other":
    "Esta credencial é usada por {count} serviços. Mova-os para outra credencial antes de removê-la.",
  "registryCredentials.replaceChoice": "Credencial de substituição",
  "registryCredentials.replaceSelect": "Selecione uma credencial",
  "registryCredentials.replaceNew": "Adicionar nova credencial",
  "registryCredentials.replaceValidate": "Validar substituição",
  "registryCredentials.replaceConfirm": "Substituir e remover",
  "registryCredentials.replaceInvalidServices":
    "A credencial de substituição não consegue baixar imagens para {services}.",
  "registryCredentials.replaceError":
    "Não foi possível substituir a credencial do registro.",
  "registryCredentials.replaceLoadError":
    "Não foi possível verificar quais serviços usam esta credencial.",
  "registryCredentials.replaceRetry": "Tentar novamente",
  "registryCredentials.replaceChange": "Alterar substituição",
  "registryCredentials.replaceSuccess_one":
    "{name} removida e {count} serviço atualizado.",
  "registryCredentials.replaceSuccess_many":
    "{name} removida e {count} serviços atualizados.",
  "registryCredentials.replaceSuccess_other":
    "{name} removida e {count} serviços atualizados.",
  "registryCredentials.emptyTitle": "Nenhuma credencial de registro",
  "registryCredentials.emptyBody":
    "Adicione uma credencial para que um serviço possa fazer pull de uma imagem de um registro privado.",
  "registryCredentials.forbiddenTitle": "Não autorizado",
  "registryCredentials.forbiddenBody":
    "Você não tem permissão para gerenciar as credenciais de registro deste workspace.",
  "registryCredentials.errorTitle":
    "Não foi possível carregar as credenciais de registro",
  "registryCredentials.errorBody": "Algo deu errado. Tente novamente.",
  "registryCredentials.create": "Adicionar credencial",
  "registryCredentials.createTitle": "Adicionar credencial",
  "registryCredentials.createDescription":
    "Saiba mais sobre como armazenar {link} externas.",
  "registryCredentials.fieldUsername": "Usuário",
  "registryCredentials.fieldAuthToken": "Token de acesso pessoal",
  "registryCredentials.usernameControl":
    "Não pode conter caracteres de controle",
  "registryCredentials.usernameTooLong": "No máximo 253 bytes",
  "registryCredentials.authTokenTooLong": "No máximo 64 KiB",
  "registryCredentials.fieldName": "Nome",
  "registryCredentials.createCancel": "Cancelar",
  "registryCredentials.createSubmit": "Adicionar credencial",
  "registryCredentials.createSuccess": "Credencial adicionada para {host}",
  "registryCredentials.createError":
    "Não foi possível adicionar a credencial de registro",
  "registryCredentials.edit": "Editar",
  "registryCredentials.editTitle": "Editar credencial de registro",
  "registryCredentials.editDescription":
    "Renomeie a credencial, altere o usuário ou faça a rotação do token. O registro não pode ser alterado.",
  "registryCredentials.editSubmit": "Salvar alterações",
  "registryCredentials.fieldAuthTokenKeep":
    "Deixe em branco para manter o token atual",
  "registryCredentials.fieldAuthTokenKeepHint":
    "O token armazenado nunca é exibido. Informe um novo valor apenas para fazer a rotação.",
  "registryCredentials.updateSuccess": "Credencial de registro atualizada.",
  "registryCredentials.updateError":
    "Não foi possível atualizar a credencial de registro.",
  "registryCredentials.createDescriptionLink": "credenciais de registro",
  "registryCredentials.fieldNamePlaceholder": "Minha credencial",
  "registryCredentials.fieldRegistry": "Registro",
  "registryCredentials.fieldRegistryPlaceholder": "Selecione um registro",
  "registryCredentials.fieldAuthTokenOrPassword":
    "Token de acesso pessoal ou senha",
  "registryCredentials.helpGithub":
    "Você precisa criar um token de acesso pessoal com a permissão {permission} em {link} {path}.",
  "registryCredentials.helpGitlab":
    "Você precisa criar um token de acesso pessoal com a permissão {permission} no {link}, em {path}.",
  "registryCredentials.helpDocker":
    "Informe seu usuário e senha do Docker Hub, ou crie um token de acesso com permissão {permission} para usar no lugar da senha em {link} {path}.",
  "registryCredentials.helpGoogle":
    "Você precisa criar uma conta de serviço com a permissão {permission} no {link}.",
  "registryCredentials.helpEcr":
    "O usuário é o ID da conta da AWS dona do repositório do ECR. O token de acesso pessoal é a saída do comando {command}. Consulte {link} para mais informações.",
  "registryCredentials.helpEcrLink": "a documentação da AWS",
  "registryCredentials.fieldRegistryImmutable":
    "O registro não pode ser alterado após a criação.",
};

export default ptRegistryCredentials;
