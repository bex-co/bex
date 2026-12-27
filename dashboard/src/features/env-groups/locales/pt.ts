const ptEnvGroups: Record<string, string> = {
  "envGroups.resourceType": "Grupo de ambiente",
  "envGroups.pageTitle": "Grupos de ambiente",
  "envGroups.pageDescription":
    "Compartilhe variáveis de ambiente e arquivos secretos entre serviços.",
  "envGroups.newButton": "Novo grupo de ambiente",
  "envGroups.createVarsTitle": "Variáveis de ambiente",
  "envGroups.createVarsDescription":
    "Defina valores literais ou gere segredos fortes durante a criação.",
  "envGroups.varKeyLabel": "Chave",
  "envGroups.varKeyPlaceholder": "API_TOKEN",
  "envGroups.varValueLabel": "Valor",
  "envGroups.varValuePlaceholder": "Valor secreto",
  "envGroups.generateValue": "Gerar",
  "envGroups.addInitialVar": "Adicionar variável de ambiente",
  "envGroups.importEnv": "Importar de .env",
  "envGroups.createFilesTitle": "Arquivos secretos",
  "envGroups.createFilesDescription":
    "Os arquivos são criptografados e montados em /etc/secrets.",
  "envGroups.fileNameLabel": "Nome do arquivo",
  "envGroups.fileNamePlaceholder": "credentials.json",
  "envGroups.fileContentLabel": "Conteúdo",
  "envGroups.fileContentPlaceholder": "Conteúdo do arquivo",
  "envGroups.addInitialFile": "Adicionar arquivo secreto",
  "envGroups.servicesLoading": "Carregando serviços do workspace…",
  "envGroups.invalidInitialContents":
    "Corrija as variáveis e os arquivos marcados acima antes de criar o grupo.",
  "envGroups.nameLabel": "Nome do grupo",
  "envGroups.namePlaceholder": "shared-production",
  "envGroups.invalidName": "Informe um nome para o grupo.",
  "envGroups.cancel": "Cancelar",
  "envGroups.createSubmit": "Criar grupo de ambiente",
  "envGroups.emptyTitle": "Você não tem grupos de ambiente.",
  "envGroups.emptyBody":
    "Crie um grupo para gerenciar a configuração compartilhada antes de vinculá-lo a um serviço.",
  "envGroups.serviceCount_one": "{count} serviço vinculado",
  "envGroups.serviceCount_many": "{count} de serviços vinculados",
  "envGroups.serviceCount_other": "{count} serviços vinculados",
  "envGroups.metadataTitle": "Metadados do grupo",
  "envGroups.ownerLabel": "Proprietário",
  "envGroups.environmentLabel": "Ambiente",
  "envGroups.workspaceLabel": "Workspace",
  "envGroups.workspaceScope": "Workspace (sem ambiente)",
  "envGroups.environmentLookupLoading": "Carregando ambiente…",
  "envGroups.environmentLookupFailed": "Não foi possível carregar o ambiente",
  "envGroups.unknownEnvironment": "Ambiente desconhecido ({id})",
  "envGroups.createdAtLabel": "Criado",
  "envGroups.updatedAtLabel": "Atualizado",
  "envGroups.availabilityLabel": "Status",
  "envGroups.availabilityBusy":
    "Salvamento em andamento — tente novamente em instantes",
  "envGroups.availabilityRepairRequired":
    "Recuperação necessária — {support} se isso persistir",
  "envGroups.unavailableTitle": "Grupos de ambiente indisponíveis",
  "envGroups.unavailableBody":
    "O armazenamento de segredos não está configurado para esta instalação.",
  "envGroups.forbiddenTitle": "Sem autorização",
  "envGroups.forbiddenBody":
    "Você não tem permissão para ver ou gerenciar grupos de ambiente.",
  "envGroups.genericTitle": "Não foi possível carregar os grupos de ambiente",
  "envGroups.genericBody": "Algo deu errado. Tente novamente.",
  "envGroups.errorTitle": "Não foi possível carregar o conteúdo do grupo",
  "envGroups.errorBody": "Algo deu errado. Tente novamente.",
  "envGroups.backToList": "Voltar para os grupos de ambiente",
  "envGroups.renameButton": "Renomear",
  "envGroups.manageButton": "Gerenciar",
  "envGroups.moveButton": "Mover grupo",
  "envGroups.moveTitle": "Mover grupo de ambiente",
  "envGroups.moveDescription":
    "Escolha um ambiente compatível ou devolva este grupo ao escopo do workspace.",
  "envGroups.moveSubmit": "Mover grupo",
  "envGroups.moveSuccess": "Grupo de ambiente movido",
  "envGroups.moveSuccessEnvironment":
    "{name} movido para o ambiente {environment} de {project}.",
  "envGroups.moveSuccessWorkspace": "{name} movido para {workspace}.",
  "envGroups.moveError": "Não foi possível mover o grupo",
  "envGroups.cloneButton": "Clonar grupo",
  "envGroups.cloneEnvGroupButton": "Clonar grupo de ambiente",
  "envGroups.cloneTitle": "Clonar grupo de ambiente",
  "envGroups.cloneDescription":
    "Copie variáveis e arquivos para um novo grupo. Os vínculos de serviços não são copiados.",
  "envGroups.cloneSubmit": "Clonar grupo",
  "envGroups.cloneSuccess": "{name} clonado",
  "envGroups.cloneSuccessEnvironment":
    "{name} clonado para o ambiente {environment} de {project} como {cloneName}.",
  "envGroups.cloneSuccessWorkspace":
    "{name} clonado para {workspace} como {cloneName}.",
  "envGroups.cloneError": "Não foi possível clonar o grupo",
  "envGroups.environmentPlaceholder": "Selecione um ambiente",
  "envGroups.renameTitle": "Renomear grupo de ambiente",
  "envGroups.renameDescription":
    "Renomear mantém as variáveis, os arquivos e os vínculos de serviços do grupo.",
  "envGroups.renameSubmit": "Salvar nome",
  "envGroups.deleteButton": "Excluir grupo",
  "envGroups.deleteTitle": "Excluir grupo de ambiente",
  "envGroups.deleteDescription":
    "Esta ação não pode ser desfeita. Tem certeza de que deseja excluir este grupo de ambiente?",
  "envGroups.deleteDescriptionLinked":
    "Esta ação não pode ser desfeita. Ao excluir este grupo, todos os serviços vinculados perdem o acesso a ele. Isso também inicia um deploy nos serviços vinculados que têm o deploy automático ativado. Tem certeza de que deseja excluir este grupo de ambiente?",
  "envGroups.deletePrompt": "Digite {phrase} abaixo para confirmar.",
  "envGroups.deleteConfirm": "Excluir grupo de ambiente",
  "envGroups.varsTitle": "Variáveis de ambiente",
  "envGroups.varsDescription":
    "Os valores são criptografados e aplicados a todos os serviços vinculados.",
  "envGroups.varsEmptyTitle": "Nenhuma variável de ambiente",
  "envGroups.varsEmptyBody":
    "Adicione uma variável agora; o grupo não precisa estar vinculado antes.",
  "envGroups.varDeleteConfirmBody":
    "Os serviços vinculados fazem novo deploy sem esta variável, exceto um serviço baseado em repositório com deploy automático desativado, que continua atendendo com a release atual e aplica a mudança no próximo deploy.",
  "envGroups.filesTitle": "Arquivos secretos",
  "envGroups.filesDescription":
    "Os arquivos criptografados são montados em todos os serviços vinculados em /etc/secrets.",
  "envGroups.varsHiddenTitle": "As variáveis de ambiente estão ocultas",
  "envGroups.filesHiddenTitle": "Os arquivos secretos estão ocultos",
  "envGroups.contentsHidden":
    "As variáveis e os arquivos secretos estão ocultos.",
  "envGroups.countHidden": "Oculto",
  "envGroups.filesEmptyTitle": "Nenhum arquivo secreto",
  "envGroups.filesEmptyBody":
    "Adicione um arquivo agora; o grupo não precisa estar vinculado antes.",
  "envGroups.fileDeleteConfirmBody":
    "Os serviços vinculados fazem novo deploy sem este arquivo, exceto um serviço baseado em repositório com deploy automático desativado, que continua atendendo com a release atual e aplica a mudança no próximo deploy.",
  "envGroups.servicesTitle": "Serviços vinculados",
  "envGroups.servicesDescription":
    "Vincular ou desvincular um serviço altera a configuração dele: um serviço baseado em repositório com deploy automático desativado aplica a mudança no próximo deploy; os demais serviços fazem o deploy agora.",
  "envGroups.selectService": "Selecione um serviço",
  "envGroups.linkButton": "Vincular serviço",
  "envGroups.unlinkButton": "Desvincular",
  "envGroups.unlinkServiceAria": "Desvincular {name}",
  "envGroups.noLinkedServices":
    "Este grupo ainda não está vinculado a nenhum serviço. Ele continua totalmente editável.",
  "envGroups.servicesLoadError":
    "Não foi possível carregar os serviços do workspace. Os vínculos existentes continuam disponíveis abaixo.",
  "envGroups.incompatibleLink": "Vinculado fora do ambiente deste grupo",
  "envGroups.searchPlaceholder": "Pesquisar grupos de ambiente",
  "envGroups.searchLabel": "Pesquisar grupos de ambiente por nome ou ID",
  "envGroups.resetSearch": "Limpar pesquisa",
  "envGroups.noMatchesTitle": "Nenhum grupo de ambiente correspondente",
  "envGroups.noMatchesBody": "Tente outro nome ou ID, ou limpe a pesquisa.",
  "envGroups.colName": "Nome do grupo de ambiente",
  "envGroups.colEnvironment": "Ambiente",
  "envGroups.colEnvVars": "Variáveis de ambiente",
  "envGroups.colSecretFiles": "Arquivos secretos",
  "envGroups.colUpdated": "Atualizado",
  "envGroups.rolloutNote":
    "Os serviços vinculados estão fazendo novo deploy para aplicar a mudança, exceto um serviço baseado em repositório com deploy automático desativado, que a aplica no próximo deploy.",
  "envGroups.linkChangeNote":
    "A configuração do serviço mudou. Um serviço baseado em repositório com deploy automático desativado a aplica no próximo deploy; qualquer outro serviço faz o deploy agora.",
  "envGroups.unlinkChangeNote":
    "A configuração do serviço mudou. Um serviço baseado em repositório com deploy automático desativado a aplica no próximo deploy; qualquer outro serviço faz o deploy agora.",
  "envGroups.createSuccess": "{name} criado",
  "envGroups.createError": "Não foi possível criar {name}",
  "envGroups.renameSuccess": "Renomeado para {name}",
  "envGroups.renameError": "Não foi possível renomear o grupo",
  "envGroups.deleteSuccess": "{name} excluído.",
  "envGroups.deleteError": "Não foi possível excluir o grupo",
  "envGroups.linkSuccess": "Serviço vinculado",
  "envGroups.linkError": "Não foi possível vincular o serviço",
  "envGroups.unlinkSuccess": "Serviço desvinculado",
  "envGroups.unlinkError": "Não foi possível desvincular o serviço",
  "envGroups.linkedToService": "{name} foi vinculado a este serviço.",
  "envGroups.linkedToWebService": "{name} foi vinculado a este Web Service.",
  "envGroups.linkedToPrivateService":
    "{name} foi vinculado a este Private Service.",
  "envGroups.linkedToBackgroundWorker":
    "{name} foi vinculado a este Background Worker.",
  "envGroups.linkedToCronJob": "{name} foi vinculado a este Cron Job.",
  "envGroups.linkedToStaticSite": "{name} foi vinculado a este Static Site.",
  "envGroups.linkedToBuildSource":
    "{name} foi vinculado a esta fonte de build.",
  "envGroups.unlinkedFromService": "{name} foi desvinculado deste serviço.",
  "envGroups.unlinkedFromWebService":
    "{name} foi desvinculado deste Web Service.",
  "envGroups.unlinkedFromPrivateService":
    "{name} foi desvinculado deste Private Service.",
  "envGroups.unlinkedFromBackgroundWorker":
    "{name} foi desvinculado deste Background Worker.",
  "envGroups.unlinkedFromCronJob": "{name} foi desvinculado deste Cron Job.",
  "envGroups.unlinkedFromStaticSite":
    "{name} foi desvinculado deste Static Site.",
  "envGroups.unlinkedFromBuildSource":
    "{name} foi desvinculado desta fonte de build.",
  "envGroups.triggeringDeploy": "Iniciando um deploy.",
  "envGroups.triggeringBuild": "Iniciando um build.",
  "envGroups.triggeringLinkedDeploys":
    "Iniciando um deploy para cada recurso vinculado.",
  "envGroups.linkRefused":
    "Não foi possível vincular {name} a {service}. Atualize e tente novamente.",
  "envGroups.unlinkRefused":
    "Não foi possível desvincular {name} de {service}. Atualize e tente novamente.",
  "envGroups.deployNotTriggered":
    "Não foi possível iniciar um deploy. {reason}",
  "envGroups.buildNotTriggered": "Não foi possível iniciar um build. {reason}",
  "envGroups.linkedDeploysNotTriggered":
    "Não foi possível iniciar um ou mais deploys. {reason}",
  "envGroups.varSaveSuccess": "{key} salvo",
  "envGroups.varsSaveSuccess": "Variáveis de ambiente salvas",
  "envGroups.varsSaveError": "Não foi possível salvar as variáveis de ambiente",
  "envGroups.varSaveError": "Não foi possível salvar {key}",
  "envGroups.varDeleteSuccess": "{key} removido",
  "envGroups.varDeleteError": "Não foi possível remover {key}",
};

export default ptEnvGroups;
