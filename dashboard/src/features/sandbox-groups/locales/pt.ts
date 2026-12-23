import type { TranslationEntry } from "@/i18n";

const ptSandboxGroups: Record<string, TranslationEntry> = {
  "sandboxGroups.createTitle": {
    message: "Novo grupo de sandbox",
    description:
      "Title of the new-sandbox-group dialog and its entry in the + New menus",
  },
  "sandboxGroups.createDescription": {
    message:
      "Um grupo de sandbox limita quantas de suas sandboxes podem estar ativas ao mesmo tempo. Os nomes dos grupos devem ser exclusivos no seu workspace.",
    description: "New-sandbox-group dialog description",
  },
  "sandboxGroups.fieldName": {
    message: "Nome",
    description: "New-sandbox-group dialog name field label",
  },
  "sandboxGroups.fieldNamePlaceholder": {
    message: "Um nome exclusivo para o seu grupo de sandbox",
    description: "Placeholder for the new sandbox group's name",
  },
  "sandboxGroups.projectAssignmentDescription": {
    message:
      "Adicione este grupo de sandbox a um projeto e ambiente após criá-lo.",
    description:
      "Description for the Project/Environment selector on the New Sandbox Group page",
  },
  "sandboxGroups.createCancel": {
    message: "Cancelar",
    description: "Cancel button of the new-sandbox-group page",
  },
  "sandboxGroups.createSubmit": {
    message: "Criar grupo de sandbox",
    description: "Submit button of the new-sandbox-group page",
  },
  "sandboxGroups.createError": {
    message: "Não foi possível criar o grupo de sandbox. Tentar novamente?",
    description: "Error shown when creating a sandbox group fails",
  },
  "sandboxGroups.errorNameTaken": {
    message: "Nome já em uso",
    description:
      "Inline error under the name field when the group name is already taken",
  },
  "sandboxGroups.errorNameInvalid": {
    message:
      "O nome do grupo deve ter de 1 a {max} caracteres, sem espaços no início ou no fim e sem caracteres de controle.",
    description: "Inline error under the name field when the name is refused",
  },
  "sandboxGroups.errorLimitReached_one": {
    message: "Este workspace já tem o máximo de {count} grupo de sandbox.",
    description:
      "Inline alert when the workspace is at its sandbox group limit (singular)",
  },
  "sandboxGroups.errorLimitReached_many": {
    message: "Este workspace já tem o máximo de {count} de grupos de sandbox.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReached_other": {
    message: "Este workspace já tem o máximo de {count} grupos de sandbox.",
    description:
      "Inline alert when the workspace is at its sandbox group limit",
  },
  "sandboxGroups.errorLimitReachedGeneric": {
    message: "Este workspace atingiu o limite de grupos de sandbox.",
    description:
      "Inline alert for the sandbox group limit when the server names no number",
  },
  "sandboxGroups.errorLimitTitle": {
    message: "Limite de grupos de sandbox atingido",
    description: "Heading of the inline sandbox-group-limit alert",
  },
  "sandboxGroups.errorPaymentTitle": {
    message: "Forma de pagamento obrigatória",
    description: "Heading of the inline payment-method-required alert",
  },
  "sandboxGroups.errorPaymentRequired": {
    message:
      "Adicione uma forma de pagamento a este workspace para criar sandboxes.",
    description:
      "Inline alert when creating a sandbox group requires a payment method",
  },
  "sandboxGroups.addPaymentMethodAction": {
    message: "Adicionar forma de pagamento",
    description: "Link button to workspace billing to add a payment method",
  },
  "sandboxGroups.previewBadge": {
    message: "Prévia",
    description: "Badge labeling the decorative sandbox group preview panel",
  },
  "sandboxGroups.createdTitle": {
    message: "Grupo de sandbox criado",
    description: "Toast shown once a sandbox group has been created",
  },
  "sandboxGroups.createdDescription": {
    message:
      "{name} está pronto. Passe o ID dele como sandboxGroupId ao criar uma sandbox nele.",
    description: "Dialog description once a sandbox group has been created",
  },
  "sandboxGroups.createdDone": {
    message: "Concluir",
    description: "Button that closes the created-sandbox-group confirmation",
  },
  "sandboxGroups.fieldId": {
    message: "ID",
    description: "Label of the new sandbox group's ID in the confirmation",
  },
  "sandboxGroups.fieldDefault": {
    message: "Grupo padrão",
    description:
      "Label of the confirmation row that says whether the group is the workspace's default",
  },
  "sandboxGroups.defaultYes": {
    message: "Sim",
    description: "The created group is the workspace's default sandbox group",
  },
  "sandboxGroups.defaultNo": {
    message: "Não",
    description:
      "The created group is not the workspace's default sandbox group",
  },
  "sandboxGroups.fieldConcurrencyLimit": {
    message: "Limite de concorrência",
    description:
      "Label of the confirmation row with the most active sandboxes the group allows",
  },
  "sandboxGroups.copyId": {
    message: "Copiar ID do grupo de sandbox",
    description: "Accessible label of the copy button next to the group's ID",
  },
  "sandboxGroups.copied": {
    message: "ID do grupo de sandbox copiado",
    description: "Toast after copying the sandbox group ID",
  },
  "sandboxGroups.copyError": {
    message: "Não foi possível copiar o ID do grupo de sandbox",
    description: "Toast when copying the sandbox group ID fails",
  },
  "sandboxGroups.environmentLoading": {
    message: "Carregando ambientes",
    description:
      "Accessible name of the loading placeholder shown where the new-sandbox-group dialog's Environment select will appear",
  },
  "sandboxGroups.environmentsError": {
    message:
      "Não foi possível carregar seus ambientes. Você ainda pode criar o grupo sem um ambiente.",
    description:
      "Shown in the new-sandbox-group dialog when the workspace's environments could not be read; the group can still be created without one",
  },
  "sandboxGroups.errorEnvironmentGone": {
    message: "Esse ambiente não existe mais. Escolha outro ou nenhum.",
    description:
      "Inline error under the Environment select when the chosen environment was deleted before the group was created",
  },
  "sandboxGroups.pageTitle": {
    message: "Grupos de sandbox",
    description: "Heading for the workspace sandbox groups page",
  },
  "sandboxGroups.pageDescription": {
    message:
      "Gerencie os limites de concorrência e as credenciais de saída intermediadas de cada grupo.",
    description: "Subtitle for the workspace sandbox groups page",
  },
  "sandboxGroups.resourceType": {
    message: "Grupo de sandbox",
    description: "Singular resource type name for a sandbox group",
  },
  "sandboxGroups.backToList": {
    message: "Voltar para grupos de sandbox",
    description:
      "Accessible label of the back link on a sandbox group detail page",
  },
  "sandboxGroups.defaultBadge": {
    message: "Padrão",
    description: "Badge indicating the workspace default sandbox group",
  },
  "sandboxGroups.statusReady": {
    message: "Pronto",
    description:
      "Status of a sandbox group row in a project environment's resource table; Render shows every group as Ready",
  },
  "sandboxGroups.listLoadError": {
    message: "Não foi possível carregar os grupos de sandbox. Tente novamente.",
    description: "Error state when loading sandbox groups fails",
  },
  "sandboxGroups.listEmptyTitle": {
    message: "Nenhum grupo de sandbox ainda",
    description: "Empty state heading when the workspace has no sandbox groups",
  },
  "sandboxGroups.listEmptyDescription": {
    message:
      "Crie um grupo de sandbox para definir limites de concorrência e configurar credenciais de saída.",
    description: "Empty state body when the workspace has no sandbox groups",
  },
  "sandboxGroups.manageCredentialsButton": {
    message: "Credenciais",
    description:
      "Button on each sandbox group row linking to its detail and credentials",
  },
  "sandboxGroups.detailLoadError": {
    message:
      "Não foi possível carregar este grupo de sandbox. Tente novamente.",
    description: "Error state when loading a single sandbox group fails",
  },
  "sandboxGroups.credColActions": {
    message: "Ações",
    description: "Table column header for row actions",
  },
  "sandboxGroups.credPageDescription": {
    message:
      "Mantenha seus segredos seguros. A intermediação de credenciais adiciona credenciais às solicitações de saída correspondentes de cada sandbox deste grupo, para que o código do seu sandbox nunca as veja.",
    description:
      "Sentence under the Credentials page's heading (Render's Credential Brokering)",
  },
  "sandboxGroups.credRules": {
    message: "Regras",
    description: "Heading of the Credentials page's list of traffic rules",
  },
  "sandboxGroups.credAddRule": {
    message: "Adicionar regra",
    description: "Button that starts a new traffic rule",
  },
  "sandboxGroups.credLimitReached": {
    message: "Este grupo atingiu o limite de {max} regras.",
    description: "Notice when a sandbox group has as many rules as it may hold",
  },
  "sandboxGroups.credSaved": {
    message: "Credencial salva.",
    description: "Toast after a rule was saved",
  },
  "sandboxGroups.credRestored": {
    message: "Versão da credencial restaurada.",
    description: "Toast after a credential version was restored",
  },
  "sandboxGroups.credDeleted": {
    message: "Credencial excluída.",
    description: "Toast after a credential was deleted",
  },
  "sandboxGroups.credLoadError": {
    message: "Não foi possível carregar as credenciais.",
    description: "Error when a sandbox group's credentials could not be read",
  },
  "sandboxGroups.credEmptyTitle": {
    message: "Nenhuma regra ainda",
    description:
      "Empty state heading when a sandbox group has no traffic rules",
  },
  "sandboxGroups.credEmptyAdmin": {
    message:
      "Adicione uma regra para escolher quais solicitações de saída recebem uma credencial.",
    description: "Empty state sentence for a caller who can add rules",
  },
  "sandboxGroups.credEmptyReadOnly": {
    message:
      "Peça a um administrador do workspace para adicionar uma regra a este grupo de sandboxes.",
    description: "Empty state sentence for a caller who cannot add rules",
  },
  "sandboxGroups.credNoViewPermission": {
    message:
      "Você não tem permissão para ver as credenciais deste grupo de sandboxes.",
    description:
      "Shown in place of the rules to a caller who may not read them",
  },
  "sandboxGroups.credDisabled": {
    message: "Desativada",
    description: "Badge on a rule that is turned off",
  },
  "sandboxGroups.credEnabled": {
    message: "Ativada",
    description:
      "Accessible name of the switch in Edit's side panel that turns a rule on",
  },
  "sandboxGroups.credAllMethods": {
    message: "Todos os métodos",
    description: "Badge shown when a credential matches all HTTP methods",
  },
  "sandboxGroups.credAllPaths": {
    message: "Todos os caminhos",
    description: "Badge shown when a credential matches all request paths",
  },
  "sandboxGroups.credActionsLabel": {
    message: "Ações para {id}",
    description: "Accessible label of a rule's menu",
  },
  "sandboxGroups.credMenuHistory": {
    message: "Histórico de versões",
    description: "Rule menu item that opens its version history",
  },
  "sandboxGroups.credMenuEdit": {
    message: "Editar credencial",
    description: "Rule menu item that opens Edit",
  },
  "sandboxGroups.credMenuDelete": {
    message: "Excluir credencial",
    description:
      "Rule menu item, and the confirm button, that delete a credential",
  },
  "sandboxGroups.credDeleteTitle": {
    message: "Excluir a credencial?",
    description: "Title of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteBody": {
    message:
      "As solicitações correspondentes deixarão de receber esta credencial. As versões mantidas também serão excluídas.",
    description: "Body of the confirmation that deletes a credential",
  },
  "sandboxGroups.credDeleteError": {
    message: "Não foi possível excluir a credencial. Tente novamente.",
    description: "Fallback when deleting a credential fails",
  },
  "sandboxGroups.credNewRuleTitle": {
    message: "Nova regra",
    description:
      "Title of the rule dialog's first step, where a provider is chosen",
  },
  "sandboxGroups.credStepProviderHelp": {
    message: "Que tipo de credencial é esta?",
    description: "First step of New Traffic Rule: choosing a provider",
  },
  "sandboxGroups.credPresetCustom": {
    message: "Personalizado",
    description: "The provider choice for any other API",
  },
  "sandboxGroups.credStepBasics": {
    message: "Informações básicas",
    description: "Step of the rule dialog: the credential's id and secret",
  },
  "sandboxGroups.credStepBasicsHelp": {
    message: "Dê um nome à sua credencial e adicione o valor secreto.",
    description: "Sentence under the Basics step's heading",
  },
  "sandboxGroups.credStepMatching": {
    message: "Correspondência de tráfego",
    description: "Step of the rule dialog: which requests the rule matches",
  },
  "sandboxGroups.credStepMatchingHelp": {
    message: "Escolha as solicitações que devem receber credenciais.",
    description: "Sentence under the Traffic Matching step's heading",
  },
  "sandboxGroups.credStepInjection": {
    message: "Injeção de credenciais",
    description:
      "Step of the rule dialog: how the secret is added to a request",
  },
  "sandboxGroups.credStepInjectionHelp": {
    message:
      "Selecione os valores a serem adicionados às solicitações correspondentes.",
    description: "Sentence under the Credential Injection step's heading",
  },
  "sandboxGroups.credStepReview": {
    message: "Resumo",
    description: "Last step of New Traffic Rule",
  },
  "sandboxGroups.credStepReviewHelp": {
    message: "Revise e crie sua regra de correspondência de tráfego.",
    description: "Sentence under the Summary step's heading",
  },
  "sandboxGroups.credSetUpProvider": {
    message: "Configurar {provider}",
    description: "Basics step heading after choosing a provider preset",
  },
  "sandboxGroups.credSetUpCustom": {
    message: "Configurar credencial",
    description: "Basics step heading after choosing Custom",
  },
  "sandboxGroups.credSetUpKeys": {
    message:
      "Acesse <a>{name}</a> e crie uma chave de API. Compartilhe-a aqui.",
    description:
      "Basics' sentence after choosing a preset; <a> links to the page where the provider's keys are made, which {name} names",
  },
  "sandboxGroups.credKeysBex": {
    message: "as configurações da conta bex",
    description:
      "The page of bex's account settings where API keys are made, linked from the bex API preset",
  },
  "sandboxGroups.credKeysOpenAI": {
    message: "o painel da OpenAI",
    description:
      "OpenAI's page where API keys are made, linked from the ChatGPT preset",
  },
  "sandboxGroups.credKeysGoogle": {
    message: "o Google AI Studio",
    description:
      "Google's page where API keys are made, linked from the Google preset",
  },
  "sandboxGroups.credKeysAnthropic": {
    message: "o Claude Console",
    description:
      "Anthropic's page where API keys are made, linked from the Anthropic preset",
  },
  "sandboxGroups.credKeysGithub": {
    message: "as configurações de tokens do GitHub",
    description:
      "GitHub's page where tokens are made, linked from the GitHub preset",
  },
  "sandboxGroups.credFieldId": {
    message: "ID da credencial",
    description: "Form label for credential ID",
  },
  "sandboxGroups.credRequired": {
    message: "Obrigatório",
    description: "Error under a required field left empty",
  },
  "sandboxGroups.credIdInvalid": {
    message: "Use caracteres seguros para URL; IDs não podem começar com rnd-.",
    description: "Error under an invalid credential id",
  },
  "sandboxGroups.credReplaceSecret": {
    message: "Substituir valor secreto",
    description: "Checkbox in Edit that reveals a new secret value",
  },
  "sandboxGroups.credFieldSecret": {
    message: "Valor secreto",
    description: "Label of the write-only secret value",
  },
  "sandboxGroups.credSecretHelp": {
    message:
      "Os valores são somente de gravação e não podem ser recuperados. Um valor vazio é permitido.",
    description: "Help under the secret value",
  },
  "sandboxGroups.credSecretInvalid": {
    message: "Use no máximo 5 KiB, sem quebras de linha ou caracteres nulos.",
    description:
      "Error under a secret value that is too long or has line breaks",
  },
  "sandboxGroups.credHostName": {
    message: "Nome do host",
    description:
      "Label of the host a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credHostHelp": {
    message: "Nome de host público exato, sem esquema, porta ou curinga.",
    description: "Help under the host name",
  },
  "sandboxGroups.credHostReadOnlyHelp": {
    message: "Alterar o domínio requer permissão para gerenciar segredos.",
    description:
      "Help under the read-only host name for a caller who cannot change it",
  },
  "sandboxGroups.credHostInvalid": {
    message: "Insira um nome de host sem esquema, porta ou curinga.",
    description: "Error under an invalid host name",
  },
  "sandboxGroups.credAdditionalConditions": {
    message: "Condições adicionais",
    description:
      "Heading over the methods and paths a rule matches, and the Summary section showing them",
  },
  "sandboxGroups.credMethodsLegend": {
    message: "Métodos HTTP",
    description: "Legend of the HTTP method checkboxes",
  },
  "sandboxGroups.credMethodsHelp": {
    message: "Escolha quais métodos de solicitação podem usar esta credencial.",
    description: "Help under the HTTP methods legend",
  },
  "sandboxGroups.credPaths": {
    message: "Caminhos",
    description:
      "Label of the paths a rule matches, and its Summary and version history row",
  },
  "sandboxGroups.credPathsHelp": {
    message:
      "Um caminho por linha. Deixe em branco para permitir todos os caminhos.",
    description: "Help under the paths",
  },
  "sandboxGroups.credPathsInvalid": {
    message:
      "Use caminhos começando com /, com curingas para corresponder a um ou mais segmentos do caminho da solicitação",
    description: "Error under paths that are not exact absolute paths",
  },
  "sandboxGroups.credPathExamples": {
    message: "Exemplos de caminhos",
    description:
      "Accessible name and title of the popover explaining path wildcards",
  },
  "sandboxGroups.credPathExamplesHelp": {
    message:
      "Um caminho pode usar curingas para corresponder a um ou mais segmentos do caminho da solicitação.",
    description: "First sentence of the Path examples popover",
  },
  "sandboxGroups.credPathExamplesPath": {
    message: "Caminho",
    description: "Column header of the Path examples table: the path",
  },
  "sandboxGroups.credPathExamplesDescription": {
    message: "Descrição",
    description:
      "Column header of the Path examples table: what the path matches",
  },
  "sandboxGroups.credPathExampleExact": {
    message:
      "Corresponde a solicitações exatamente para o caminho <c>/user</c>.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleOne": {
    message:
      "Corresponde a solicitações com exatamente um segmento entre <c>/users</c> e <c>/repos</c> (por exemplo, <c>/users/example/repos</c>).",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credPathExampleMany": {
    message:
      "Corresponde a solicitações com um ou mais segmentos entre <c>/users</c> e <c>/repos</c>.",
    description: "Path examples row; <c> marks a path, kept as it is",
  },
  "sandboxGroups.credValues": {
    message: "Valores",
    description:
      "Legend over the injection type, name and template, and the Summary section showing them",
  },
  "sandboxGroups.credValuesHelp": {
    message:
      "Use {token} onde o segredo deve entrar, por exemplo Bearer {token}.",
    description:
      "Sentence under the Values legend; {token} is the secret placeholder",
  },
  "sandboxGroups.credInjectionType": {
    message: "Tipo de injeção",
    description: "Hidden label of the injection type select",
  },
  "sandboxGroups.credInjectionHeader": {
    message: "Cabeçalho",
    description: "Injection type: an HTTP header",
  },
  "sandboxGroups.credInjectionBasic": {
    message: "Autenticação básica",
    description: "Injection type: HTTP Basic authentication",
  },
  "sandboxGroups.credInjectionCookie": {
    message: "Cookie HTTP",
    description: "Injection type option for HTTP cookie",
  },
  "sandboxGroups.credInjectionQuery": {
    message: "Parâmetro de consulta",
    description: "Injection type: a URL query parameter",
  },
  "sandboxGroups.credHeaderName": {
    message: "Nome do cabeçalho",
    description:
      "Hidden label and placeholder of the header a Header injection sets",
  },
  "sandboxGroups.credCookieName": {
    message: "Nome do cookie",
    description:
      "Hidden label and placeholder of the cookie a Cookie injection sets",
  },
  "sandboxGroups.credQueryName": {
    message: "Nome do parâmetro de consulta",
    description:
      "Hidden label and placeholder of the parameter a Query parameter injection sets",
  },
  "sandboxGroups.credTemplate": {
    message: "Modelo de valor",
    description:
      "Hidden label of the value template, and its version history row",
  },
  "sandboxGroups.credTemplateInvalid": {
    message: "Inclua {token} no máximo cinco vezes, sem outras substituições.",
    description:
      "Error under an invalid value template; {token} is the secret placeholder",
  },
  "sandboxGroups.credCurrentSecret": {
    message: "Valor secreto atual",
    description: "Note in Edit that the stored secret stays",
  },
  "sandboxGroups.credMethods": {
    message: "Métodos",
    description:
      "Summary and version history row: the HTTP methods a rule matches",
  },
  "sandboxGroups.credRequestsMatching": {
    message: "Solicitações correspondentes",
    description: "Summary section: the host a rule matches",
  },
  "sandboxGroups.credEdit": {
    message: "Editar",
    description: "Button on each Summary section that returns to its step",
  },
  "sandboxGroups.credEditRequestsMatching": {
    message: "Editar solicitações correspondentes",
    description:
      "Accessible name of the Summary's Edit button for Requests matching",
  },
  "sandboxGroups.credEditAdditionalConditions": {
    message: "Editar condições adicionais",
    description:
      "Accessible name of the Summary's Edit button for Additional conditions",
  },
  "sandboxGroups.credEditValues": {
    message: "Editar valores",
    description: "Accessible name of the Summary's Edit button for Values",
  },
  "sandboxGroups.credBack": {
    message: "Voltar",
    description: "Button that returns to the previous step",
  },
  "sandboxGroups.credContinue": {
    message: "Continuar",
    description: "Button that checks a step and opens the next",
  },
  "sandboxGroups.credCreateRule": {
    message: "Criar regra",
    description: "Button on Summary that creates the rule",
  },
  "sandboxGroups.credSave": {
    message: "Salvar",
    description: "Button that saves an edited credential",
  },
  "sandboxGroups.credSaveError": {
    message:
      "Não foi possível salvar a credencial. Verifique a configuração e suas permissões e tente novamente.",
    description: "Fallback when saving a credential fails",
  },
  "sandboxGroups.credDiscardTitle": {
    message: "Descartar alterações não salvas?",
    description: "Title asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credDiscardBody": {
    message: "Suas alterações nesta credencial não foram salvas.",
    description: "Body asking before a dirty credential dialog closes",
  },
  "sandboxGroups.credKeepEditing": {
    message: "Continuar editando",
    description: "Button that returns to the credential dialog",
  },
  "sandboxGroups.credDiscard": {
    message: "Descartar",
    description: "Button that closes the credential dialog without saving",
  },
  "sandboxGroups.credUnsavedLabel": {
    message: "credencial",
    description:
      "What the page's unsaved-changes warning names while a credential dialog has changes",
  },
  "sandboxGroups.credUpdatedOn": {
    message: "Atualizada em {date}",
    description:
      "Date the edited credential last changed, in Edit's side panel",
  },
  "sandboxGroups.credNoVersion": {
    message: "Nenhuma versão disponível",
    description: "Edit's side panel when the credential has no version",
  },
  "sandboxGroups.credSettingsNav": {
    message: "Configurações da credencial",
    description: "Accessible name of Edit's step navigation",
  },
  "sandboxGroups.credHistoryLabel": {
    message: "Histórico de {id}",
    description: "Accessible name of a credential's version history",
  },
  "sandboxGroups.credHistoryDescription": {
    message:
      "Configuração e histórico de versões da credencial. Os valores secretos nunca são exibidos.",
    description: "Sentence under the version history's title",
  },
  "sandboxGroups.credInjection": {
    message: "Injeção",
    description: "Version history row: how a credential is injected",
  },
  "sandboxGroups.credHistoryError": {
    message: "Não foi possível carregar o histórico de versões.",
    description: "Version history when its versions could not be read",
  },
  "sandboxGroups.credVersionsHeading": {
    message: "Versões",
    description: "Heading of a credential's retained versions",
  },
  "sandboxGroups.credVersionsHelp": {
    message:
      "A restauração cria uma nova revisão usando a configuração e o valor secreto da versão selecionada.",
    description: "Sentence under the Versions heading",
  },
  "sandboxGroups.credNoVersions": {
    message: "Nenhuma versão mantida.",
    description: "Version history with no retained versions",
  },
  "sandboxGroups.credVersion": {
    message: "Versão {version}",
    description: "A retained version",
  },
  "sandboxGroups.credVersionCurrent": {
    message: "Versão {version} (atual)",
    description: "The version a credential is on",
  },
  "sandboxGroups.credRestoreVersion": {
    message: "Restaurar versão {version}",
    description: "Button that restores a version",
  },
  "sandboxGroups.credFingerprint": {
    message: "Impressão digital: {fingerprint}",
    description: "A version's fingerprint",
  },
  "sandboxGroups.credRestoredFrom": {
    message: "Restaurada da versão {version}",
    description: "The version a restored version was copied from",
  },
  "sandboxGroups.credRestoreTitle": {
    message: "Restaurar a versão {version}?",
    description: "Title of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreBody": {
    message:
      "Isso substitui a configuração e o segredo atuais de {id}. As solicitações correspondentes usarão a credencial restaurada.",
    description: "Body of the confirmation that restores a version",
  },
  "sandboxGroups.credRestoreConfirm": {
    message: "Restaurar versão",
    description: "Button that confirms a restore",
  },
  "sandboxGroups.credRestoreError": {
    message:
      "Não foi possível restaurar esta versão. Ela pode não estar mais mantida. Feche e reabra o histórico de versões para atualizá-lo.",
    description: "Fallback when restoring a version fails",
  },
  "sandboxGroups.credErrorExists": {
    message: 'Já existe uma credencial com o ID "{id}" neste grupo.',
    description: "Inline error when creating a duplicate credential ID",
  },
  "sandboxGroups.credErrorBusy": {
    message:
      "Outra atualização de credenciais está em andamento neste grupo. Tente novamente em instantes.",
    description:
      "Error when concurrent credential writes contend on the group lock",
  },
  "sandboxGroups.credErrorUnavailable": {
    message: "O armazenamento de credenciais está indisponível no momento.",
    description:
      "Error when OpenBao credential storage is unconfigured or unreachable",
  },
  "sandboxGroups.credErrorVersionNotFound": {
    message: "Essa versão da credencial não está mais retida.",
    description: "Error when restoring an evicted or unknown version",
  },
};

export default ptSandboxGroups;
