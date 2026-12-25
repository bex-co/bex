const ptSandboxGroups: Record<string, string> = {
  "sandboxGroups.createTitle": "Novo grupo de sandbox",
  "sandboxGroups.createDescription":
    "Um grupo de sandbox limita quantas de suas sandboxes podem estar ativas ao mesmo tempo. Os nomes dos grupos devem ser exclusivos no seu workspace.",
  "sandboxGroups.fieldName": "Nome",
  "sandboxGroups.fieldNamePlaceholder":
    "Um nome exclusivo para o seu grupo de sandbox",
  "sandboxGroups.projectAssignmentDescription":
    "Adicione este grupo de sandbox a um projeto e ambiente após criá-lo.",
  "sandboxGroups.createCancel": "Cancelar",
  "sandboxGroups.createSubmit": "Criar grupo de sandbox",
  "sandboxGroups.createError":
    "Não foi possível criar o grupo de sandbox. Tentar novamente?",
  "sandboxGroups.errorNameTaken": "Nome já em uso",
  "sandboxGroups.errorNameInvalid":
    "O nome do grupo deve ter de 1 a {max} caracteres, sem espaços no início ou no fim e sem caracteres de controle.",
  "sandboxGroups.errorLimitReached_one":
    "Este workspace já tem o máximo de {count} grupo de sandbox.",
  "sandboxGroups.errorLimitReached_many":
    "Este workspace já tem o máximo de {count} de grupos de sandbox.",
  "sandboxGroups.errorLimitReached_other":
    "Este workspace já tem o máximo de {count} grupos de sandbox.",
  "sandboxGroups.errorLimitReachedGeneric":
    "Este workspace atingiu o limite de grupos de sandbox.",
  "sandboxGroups.errorLimitTitle": "Limite de grupos de sandbox atingido",
  "sandboxGroups.errorPaymentTitle": "Forma de pagamento obrigatória",
  "sandboxGroups.errorPaymentRequired":
    "Adicione uma forma de pagamento a este workspace para criar sandboxes.",
  "sandboxGroups.addPaymentMethodAction": "Adicionar forma de pagamento",
  "sandboxGroups.previewBadge": "Prévia",
  "sandboxGroups.createdTitle": "Grupo de sandbox criado",
  "sandboxGroups.createdDescription":
    "{name} está pronto. Passe o ID dele como sandboxGroupId ao criar uma sandbox nele.",
  "sandboxGroups.createdDone": "Concluir",
  "sandboxGroups.fieldId": "ID",
  "sandboxGroups.fieldDefault": "Grupo padrão",
  "sandboxGroups.defaultYes": "Sim",
  "sandboxGroups.defaultNo": "Não",
  "sandboxGroups.fieldConcurrencyLimit": "Limite de concorrência",
  "sandboxGroups.copyId": "Copiar ID do grupo de sandbox",
  "sandboxGroups.copied": "ID do grupo de sandbox copiado",
  "sandboxGroups.copyError": "Não foi possível copiar o ID do grupo de sandbox",
  "sandboxGroups.environmentLoading": "Carregando ambientes",
  "sandboxGroups.environmentsError":
    "Não foi possível carregar seus ambientes. Você ainda pode criar o grupo sem um ambiente.",
  "sandboxGroups.errorEnvironmentGone":
    "Esse ambiente não existe mais. Escolha outro ou nenhum.",
  "sandboxGroups.pageTitle": "Grupos de sandbox",
  "sandboxGroups.pageDescription":
    "Gerencie os limites de concorrência e as credenciais de saída intermediadas de cada grupo.",
  "sandboxGroups.resourceType": "Grupo de sandbox",
  "sandboxGroups.backToList": "Voltar para grupos de sandbox",
  "sandboxGroups.defaultBadge": "Padrão",
  "sandboxGroups.statusReady": "Pronto",
  "sandboxGroups.listLoadError":
    "Não foi possível carregar os grupos de sandbox. Tente novamente.",
  "sandboxGroups.listEmptyTitle": "Nenhum grupo de sandbox ainda",
  "sandboxGroups.listEmptyDescription":
    "Crie um grupo de sandbox para definir limites de concorrência e configurar credenciais de saída.",
  "sandboxGroups.manageCredentialsButton": "Credenciais",
  "sandboxGroups.detailLoadError":
    "Não foi possível carregar este grupo de sandbox. Tente novamente.",
  "sandboxGroups.credColActions": "Ações",
  "sandboxGroups.credPageDescription":
    "Mantenha seus segredos seguros. A intermediação de credenciais adiciona credenciais às solicitações de saída correspondentes de cada sandbox deste grupo, para que o código do seu sandbox nunca as veja.",
  "sandboxGroups.credRules": "Regras",
  "sandboxGroups.credAddRule": "Adicionar regra",
  "sandboxGroups.credLimitReached":
    "Este grupo atingiu o limite de {max} regras.",
  "sandboxGroups.credSaved": "Credencial salva.",
  "sandboxGroups.credRestored": "Versão da credencial restaurada.",
  "sandboxGroups.credDeleted": "Credencial excluída.",
  "sandboxGroups.credLoadError": "Não foi possível carregar as credenciais.",
  "sandboxGroups.credEmptyTitle": "Nenhuma regra ainda",
  "sandboxGroups.credEmptyAdmin":
    "Adicione uma regra para escolher quais solicitações de saída recebem uma credencial.",
  "sandboxGroups.credEmptyReadOnly":
    "Peça a um administrador do workspace para adicionar uma regra a este grupo de sandboxes.",
  "sandboxGroups.credNoViewPermission":
    "Você não tem permissão para ver as credenciais deste grupo de sandboxes.",
  "sandboxGroups.credDisabled": "Desativada",
  "sandboxGroups.credEnabled": "Ativada",
  "sandboxGroups.credAllMethods": "Todos os métodos",
  "sandboxGroups.credAllPaths": "Todos os caminhos",
  "sandboxGroups.credActionsLabel": "Ações para {id}",
  "sandboxGroups.credMenuHistory": "Histórico de versões",
  "sandboxGroups.credMenuEdit": "Editar credencial",
  "sandboxGroups.credMenuDelete": "Excluir credencial",
  "sandboxGroups.credDeleteTitle": "Excluir a credencial?",
  "sandboxGroups.credDeleteBody":
    "As solicitações correspondentes deixarão de receber esta credencial. As versões mantidas também serão excluídas.",
  "sandboxGroups.credDeleteError":
    "Não foi possível excluir a credencial. Tente novamente.",
  "sandboxGroups.credNewRuleTitle": "Nova regra",
  "sandboxGroups.credStepProviderHelp": "Que tipo de credencial é esta?",
  "sandboxGroups.credPresetCustom": "Personalizado",
  "sandboxGroups.credStepBasics": "Informações básicas",
  "sandboxGroups.credStepBasicsHelp":
    "Dê um nome à sua credencial e adicione o valor secreto.",
  "sandboxGroups.credStepMatching": "Correspondência de tráfego",
  "sandboxGroups.credStepMatchingHelp":
    "Escolha as solicitações que devem receber credenciais.",
  "sandboxGroups.credStepInjection": "Injeção de credenciais",
  "sandboxGroups.credStepInjectionHelp":
    "Selecione os valores a serem adicionados às solicitações correspondentes.",
  "sandboxGroups.credStepReview": "Resumo",
  "sandboxGroups.credStepReviewHelp":
    "Revise e crie sua regra de correspondência de tráfego.",
  "sandboxGroups.credSetUpProvider": "Configurar {provider}",
  "sandboxGroups.credSetUpCustom": "Configurar credencial",
  "sandboxGroups.credSetUpKeys":
    "Acesse <a>{name}</a> e crie uma chave de API. Compartilhe-a aqui.",
  "sandboxGroups.credKeysBex": "as configurações da conta bex",
  "sandboxGroups.credKeysOpenAI": "o painel da OpenAI",
  "sandboxGroups.credKeysGoogle": "o Google AI Studio",
  "sandboxGroups.credKeysAnthropic": "o Claude Console",
  "sandboxGroups.credKeysGithub": "as configurações de tokens do GitHub",
  "sandboxGroups.credFieldId": "ID da credencial",
  "sandboxGroups.credRequired": "Obrigatório",
  "sandboxGroups.credIdInvalid":
    "Use caracteres seguros para URL; IDs não podem começar com rnd-.",
  "sandboxGroups.credReplaceSecret": "Substituir valor secreto",
  "sandboxGroups.credFieldSecret": "Valor secreto",
  "sandboxGroups.credSecretHelp":
    "Os valores são somente de gravação e não podem ser recuperados. Um valor vazio é permitido.",
  "sandboxGroups.credSecretInvalid":
    "Use no máximo 5 KiB, sem quebras de linha ou caracteres nulos.",
  "sandboxGroups.credHostName": "Nome do host",
  "sandboxGroups.credHostHelp":
    "Nome de host público exato, sem esquema, porta ou curinga.",
  "sandboxGroups.credHostReadOnlyHelp":
    "Alterar o domínio requer permissão para gerenciar segredos.",
  "sandboxGroups.credHostInvalid":
    "Insira um nome de host sem esquema, porta ou curinga.",
  "sandboxGroups.credAdditionalConditions": "Condições adicionais",
  "sandboxGroups.credMethodsLegend": "Métodos HTTP",
  "sandboxGroups.credMethodsHelp":
    "Escolha quais métodos de solicitação podem usar esta credencial.",
  "sandboxGroups.credPaths": "Caminhos",
  "sandboxGroups.credPathsHelp":
    "Um caminho por linha. Deixe em branco para permitir todos os caminhos.",
  "sandboxGroups.credPathsInvalid":
    "Use caminhos começando com /, com curingas para corresponder a um ou mais segmentos do caminho da solicitação",
  "sandboxGroups.credPathExamples": "Exemplos de caminhos",
  "sandboxGroups.credPathExamplesHelp":
    "Um caminho pode usar curingas para corresponder a um ou mais segmentos do caminho da solicitação.",
  "sandboxGroups.credPathExamplesPath": "Caminho",
  "sandboxGroups.credPathExamplesDescription": "Descrição",
  "sandboxGroups.credPathExampleExact":
    "Corresponde a solicitações exatamente para o caminho <c>/user</c>.",
  "sandboxGroups.credPathExampleOne":
    "Corresponde a solicitações com exatamente um segmento entre <c>/users</c> e <c>/repos</c> (por exemplo, <c>/users/example/repos</c>).",
  "sandboxGroups.credPathExampleMany":
    "Corresponde a solicitações com um ou mais segmentos entre <c>/users</c> e <c>/repos</c>.",
  "sandboxGroups.credValues": "Valores",
  "sandboxGroups.credValuesHelp":
    "Use {token} onde o segredo deve entrar, por exemplo Bearer {token}.",
  "sandboxGroups.credInjectionType": "Tipo de injeção",
  "sandboxGroups.credInjectionHeader": "Cabeçalho",
  "sandboxGroups.credInjectionBasic": "Autenticação básica",
  "sandboxGroups.credInjectionCookie": "Cookie HTTP",
  "sandboxGroups.credInjectionQuery": "Parâmetro de consulta",
  "sandboxGroups.credHeaderName": "Nome do cabeçalho",
  "sandboxGroups.credCookieName": "Nome do cookie",
  "sandboxGroups.credQueryName": "Nome do parâmetro de consulta",
  "sandboxGroups.credTemplate": "Modelo de valor",
  "sandboxGroups.credTemplateInvalid":
    "Inclua {token} no máximo cinco vezes, sem outras substituições.",
  "sandboxGroups.credCurrentSecret": "Valor secreto atual",
  "sandboxGroups.credMethods": "Métodos",
  "sandboxGroups.credRequestsMatching": "Solicitações correspondentes",
  "sandboxGroups.credEdit": "Editar",
  "sandboxGroups.credEditRequestsMatching":
    "Editar solicitações correspondentes",
  "sandboxGroups.credEditAdditionalConditions": "Editar condições adicionais",
  "sandboxGroups.credEditValues": "Editar valores",
  "sandboxGroups.credBack": "Voltar",
  "sandboxGroups.credContinue": "Continuar",
  "sandboxGroups.credCreateRule": "Criar regra",
  "sandboxGroups.credSave": "Salvar",
  "sandboxGroups.credSaveError":
    "Não foi possível salvar a credencial. Verifique a configuração e suas permissões e tente novamente.",
  "sandboxGroups.credDiscardTitle": "Descartar alterações não salvas?",
  "sandboxGroups.credDiscardBody":
    "Suas alterações nesta credencial não foram salvas.",
  "sandboxGroups.credKeepEditing": "Continuar editando",
  "sandboxGroups.credDiscard": "Descartar",
  "sandboxGroups.credUnsavedLabel": "credencial",
  "sandboxGroups.credUpdatedOn": "Atualizada em {date}",
  "sandboxGroups.credNoVersion": "Nenhuma versão disponível",
  "sandboxGroups.credSettingsNav": "Configurações da credencial",
  "sandboxGroups.credHistoryLabel": "Histórico de {id}",
  "sandboxGroups.credHistoryDescription":
    "Configuração e histórico de versões da credencial. Os valores secretos nunca são exibidos.",
  "sandboxGroups.credInjection": "Injeção",
  "sandboxGroups.credHistoryError":
    "Não foi possível carregar o histórico de versões.",
  "sandboxGroups.credVersionsHeading": "Versões",
  "sandboxGroups.credVersionsHelp":
    "A restauração cria uma nova revisão usando a configuração e o valor secreto da versão selecionada.",
  "sandboxGroups.credNoVersions": "Nenhuma versão mantida.",
  "sandboxGroups.credVersion": "Versão {version}",
  "sandboxGroups.credVersionCurrent": "Versão {version} (atual)",
  "sandboxGroups.credRestoreVersion": "Restaurar versão {version}",
  "sandboxGroups.credFingerprint": "Impressão digital: {fingerprint}",
  "sandboxGroups.credRestoredFrom": "Restaurada da versão {version}",
  "sandboxGroups.credRestoreTitle": "Restaurar a versão {version}?",
  "sandboxGroups.credRestoreBody":
    "Isso substitui a configuração e o segredo atuais de {id}. As solicitações correspondentes usarão a credencial restaurada.",
  "sandboxGroups.credRestoreConfirm": "Restaurar versão",
  "sandboxGroups.credRestoreError":
    "Não foi possível restaurar esta versão. Ela pode não estar mais mantida. Feche e reabra o histórico de versões para atualizá-lo.",
  "sandboxGroups.credErrorExists":
    'Já existe uma credencial com o ID "{id}" neste grupo.',
  "sandboxGroups.credErrorBusy":
    "Outra atualização de credenciais está em andamento neste grupo. Tente novamente em instantes.",
  "sandboxGroups.credErrorUnavailable":
    "O armazenamento de credenciais está indisponível no momento.",
  "sandboxGroups.credErrorVersionNotFound":
    "Essa versão da credencial não está mais retida.",
};

export default ptSandboxGroups;
