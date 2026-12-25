const ptKeyValue: Record<string, string> = {
  "keyvalue.resourceType": "Key Value",
  "keyvalue.statTotal": "Total de stores Key Value",
  "keyvalue.statAvailable": "Disponível",
  "keyvalue.statCreating": "Criando",
  "keyvalue.cardTitle": "Key Value",
  "keyvalue.colName": "Nome",
  "keyvalue.colStatus": "Status",
  "keyvalue.colPlan": "Plano de computação",
  "keyvalue.colVersion": "Versão",
  "keyvalue.colCreated": "Criado",
  "keyvalue.colActions": "Ações",
  "keyvalue.statusAvailable": "Disponível",
  "keyvalue.statusCreating": "Criando",
  "keyvalue.statusRestarting": "Reiniciando",
  "keyvalue.statusUnavailable": "Indisponível",
  "keyvalue.statusSuspended": "Suspenso",
  "keyvalue.statusUnknown": "Desconhecido",
  "keyvalue.statusReasonStatefulSetReadFailed":
    "Não foi possível verificar o status do workload do Key Value.",
  "keyvalue.statusReasonStatefulSetFailed":
    "Não foi possível atualizar o workload do Key Value, então a alteração mais recente não foi aplicada.",
  "keyvalue.statusReasonPVCReadFailed":
    "Não foi possível verificar o status do volume de armazenamento.",
  "keyvalue.statusReasonPVCResizeFailed":
    "Não foi possível redimensionar o volume de armazenamento do Key Value.",
  "keyvalue.statusReasonSecretFailed":
    "Não foi possível salvar os detalhes de conexão do Key Value.",
  "keyvalue.statusReasonCredentialSecretFailed":
    "Não foi possível salvar as credenciais do Key Value.",
  "keyvalue.statusReasonSecretRecreateFailed":
    "Não foi possível reconstruir os detalhes de conexão do Key Value.",
  "keyvalue.statusReasonServiceFailed":
    "Não foi possível configurar o endereço interno do Key Value.",
  "keyvalue.statusReasonNetworkPolicyFailed":
    "Não foi possível aplicar a política de rede do Key Value.",
  "keyvalue.statusReasonBackupNetworkPolicyFailed":
    "Não foi possível aplicar a política de rede do job de backup.",
  "keyvalue.statusReasonBackupCronJobFailed":
    "Não foi possível atualizar o agendamento do backup diário.",
  "keyvalue.statusReasonTLSIssuerMissing":
    "Não é possível ativar o acesso público: nenhum emissor de certificados está configurado.",
  "keyvalue.statusReasonCertificateFailed":
    "Não foi possível emitir o certificado para o acesso público.",
  "keyvalue.statusReasonCertificateCleanupFailed":
    "Não foi possível remover o certificado do acesso público.",
  "keyvalue.statusReasonStorageClassMissing":
    "O volume de armazenamento não tem classe de armazenamento, então não pode crescer.",
  "keyvalue.statusReasonStorageClassNotFound":
    "A classe de armazenamento do volume não foi encontrada, então ele não pode crescer.",
  "keyvalue.statusReasonStorageClassNotExpandable":
    "A classe de armazenamento do volume não permite que ele cresça.",
  "keyvalue.statusReasonStorageBlockedByQuota":
    "O volume de armazenamento não pode crescer: a cota de armazenamento do workspace não tem espaço para ele.",
  "keyvalue.statusReasonPersistenceTransitionFailed":
    "Falha ao preparar os dados armazenados para a inicialização; os dados são mantidos e será feita uma nova tentativa.",
  "keyvalue.statusReasonPersistenceSourceUnknown":
    "O modo de persistência dos dados armazenados é desconhecido, então o Key Value não pode iniciar até que um operador da plataforma o confirme. Nenhum dado foi alterado.",
  "keyvalue.statusReasonStorageShrinkRejected":
    "O armazenamento do Key Value só cresce: o volume não pode ficar menor que o tamanho atual.",
  "keyvalue.errorTitle": "Não foi possível carregar os stores Key Value",
  "keyvalue.errorBody":
    "A requisição ao bex-api falhou. Verifique sua conexão e tente novamente.",
  "keyvalue.emptyTitle": "Nenhum store Key Value ainda",
  "keyvalue.emptyBody":
    "Crie seu primeiro store Key Value gerenciado e ele aparecerá aqui.",
  "keyvalue.actionsMenu": "Ações para {name}",
  "keyvalue.actionDelete": "Excluir",
  "keyvalue.deleteConfirmTitle": "Excluir instância Key Value",
  "keyvalue.deleteConfirmBody":
    "Esta ação não pode ser desfeita. Tem certeza de que deseja excluir esta instância Key Value?",
  "keyvalue.deleteConfirmPrompt": "Digite {phrase} abaixo para confirmar.",
  "keyvalue.deleteCancel": "Cancelar",
  "keyvalue.deleteConfirm": "Excluir instância Key Value",
  "keyvalue.deleteSuccess": "Excluindo {name}…",
  "keyvalue.deleteError": "Não foi possível excluir {name}. Tente novamente.",
  "keyvalue.createButton": "Novo Key Value",
  "keyvalue.createTitle": "Novo Key Value",
  "keyvalue.createDescription":
    "Provisione uma instância gerenciada do Valkey (compatível com Redis).",
  "keyvalue.fieldName": "Nome",
  "keyvalue.fieldNamePlaceholder": "example-key-value-name",
  "keyvalue.fieldNameError":
    "Informe um nome de até 100 caracteres, sem quebras de linha ou caracteres de controle.",
  "keyvalue.fieldPlan": "Plano de computação",
  "keyvalue.fieldMaxmemoryPolicy": "Política de maxmemory",
  "keyvalue.fieldMaxmemoryRecommended": "(recomendada para caches)",
  "keyvalue.fieldMaxmemoryPolicyHint":
    "Como as chaves são removidas quando o store atinge o limite de memória.",
  "keyvalue.fieldPersistenceMode": "Modo de persistência",
  "keyvalue.fieldPersistenceModeHint":
    "Como os dados são persistidos em disco para sobreviver a uma reinicialização.",
  "keyvalue.persistenceJournalSnapshot": "Journal + Snapshot",
  "keyvalue.persistenceSnapshot": "Somente snapshot",
  "keyvalue.persistenceOff": "Desativada",
  "keyvalue.fieldPublic": "Acesso público",
  "keyvalue.fieldPublicHint":
    "Permite conexões de fora da sua rede privada via TLS.",
  "keyvalue.createCancel": "Cancelar",
  "keyvalue.createSubmit": "Criar instância Key Value",
  "keyvalue.createSuccess": "Criando {name}…",
  "keyvalue.createError": "Não foi possível criar {name}. Tente novamente.",
  "keyvalue.capLimitTitle": "Limite de Key Value atingido",
  "keyvalue.capLimitUpgrade": "Fazer upgrade do plano",
  "keyvalue.metaTitle": "Detalhes",
  "keyvalue.metaId": "ID",
  "keyvalue.metaStatus": "Status",
  "keyvalue.metaPlan": "Plano de computação",
  "keyvalue.metaConnectionLimit": "Limite de conexões",
  "keyvalue.metaVersion": "Versão",
  "keyvalue.metaPublic": "Acesso público",
  "keyvalue.metaExternalHost": "Host externo",
  "keyvalue.metaCreated": "Criado",
  "keyvalue.yes": "Sim",
  "keyvalue.publicPending":
    "Sim (endpoint externo sendo aberto: certificado pendente)",
  "keyvalue.publicFailed":
    "Sim (ainda inacessível: a emissão do certificado falhou)",
  "keyvalue.no": "Não",
  "keyvalue.connTitle": "Conexões",
  "keyvalue.connDescription":
    "Strings de conexão deste store Key Value. Reveladas somente quando você pedir — nunca exibidas automaticamente.",
  "keyvalue.internalAuthOff": "As conexões internas não exigem senha.",
  "keyvalue.internalAuthOn": "As conexões internas exigem a senha.",
  "keyvalue.internalAuthEnable": "Ativar autenticação interna",
  "keyvalue.internalAuthConfirmTitle": "Ativar a autenticação interna?",
  "keyvalue.internalAuthConfirmBody":
    "Toda conexão interna passará a exigir a senha. As conexões existentes que usam a URL sem autenticação deixarão de funcionar, e os serviços vinculados adotam a nova URL no próximo deploy; atualize-os para a URL mostrada nas informações de conexão. Isso não pode ser desfeito.",
  "keyvalue.internalAuthEnabled": "Autenticação interna ativada para {name}.",
  "keyvalue.internalAuthError":
    "Não foi possível ativar a autenticação interna. Tente novamente.",
  "keyvalue.connReveal": "Revelar informações de conexão",
  "keyvalue.connHide": "Ocultar informações de conexão",
  "keyvalue.connInternal": "URL interna do Key Value",
  "keyvalue.connExternal": "URL externa do Key Value",
  "keyvalue.connExternalPending":
    "O acesso externo está sendo ativado: um certificado publicamente confiável está sendo emitido (geralmente leva alguns minutos). A URL externa e o comando da CLI conectam quando o armazenamento aceitar conexões TLS; até lá, ele só pode ser acessado pelos seus serviços, com a URL interna. Oculte e revele novamente para atualizar.",
  "keyvalue.connExternalFailed":
    "A URL externa e o comando da CLI ainda não conectam: a emissão do certificado publicamente confiável deste armazenamento falhou, e o bex tenta novamente de forma automática. Até que tenha êxito, o armazenamento só pode ser acessado pelos seus serviços, com a URL interna.",
  "keyvalue.connExternalUnavailable":
    "Não é público. Adicione uma regra de IP de entrada em Rede para ativar o acesso externo.",
  "keyvalue.connCli": "Comando do Valkey CLI",
  "keyvalue.connErrorTitle":
    "Não foi possível carregar as informações de conexão",
  "keyvalue.connErrorBody":
    "O store pode ainda estar sendo provisionado, ou você pode não ter permissão para ver suas credenciais.",
  "keyvalue.copied": "Copiado para a área de transferência",
  "keyvalue.copyError": "Não foi possível copiar para a área de transferência",
  "keyvalue.dangerDelete": "Excluir instância Key Value",
  "keyvalue.actionSuspend": "Suspender instância Key Value",
  "keyvalue.actionResume": "Retomar instância Key Value",
  "keyvalue.confirmSuspendTitle": "Suspender instância Key Value",
  "keyvalue.confirmSuspendBody":
    "Tem certeza de que deseja suspender esta instância Key Value?",
  "keyvalue.confirmSuspendDetail":
    "Confirme que deseja suspender {name}. As conexões ativas serão encerradas, e você pode retomá-la a qualquer momento. A retenção de dados segue o modo de persistência: Desativada perde todos os dados; Somente snapshot mantém os dados até o último snapshot; Journal + Snapshot mantém as gravações até cerca do último segundo.",
  "keyvalue.confirmSuspendPrompt": "Digite {phrase} abaixo para confirmar.",
  "keyvalue.confirmCancel": "Cancelar",
  "keyvalue.toastSuspendSuccess": "Suspendendo {name}…",
  "keyvalue.toastSuspendError":
    "Não foi possível suspender {name}. Tente novamente.",
  "keyvalue.toastResumeSuccess": "Retomando {name}…",
  "keyvalue.toastResumeError":
    "Não foi possível retomar {name}. Tente novamente.",
  "keyvalue.planTitle": "Plano de computação",
  "keyvalue.planDescription":
    "Mude para um plano de computação maior; uma instância Key Value não pode passar para um menor. A mudança reinicia o store, que fica indisponível por um ou dois minutos. Os dados sobrevivem conforme o modo de persistência; um store com persistência desativada perde todas as chaves.",
  "keyvalue.planDowngradeUnavailable":
    "Uma instância Key Value não pode passar para um plano de computação menor. Crie uma nova instância neste plano e mova seus dados para ela.",
  "keyvalue.planPausedReason":
    "O plano Key Value “{name}” está temporariamente indisponível; escolha {largest} ou um plano menor.",
  "keyvalue.planPickerSave": "Salvar",
  "keyvalue.planPickerCancel": "Cancelar",
  "keyvalue.reviewComputeLead": "Revise sua seleção de computação.",
  "keyvalue.reviewUnavailable":
    "Sua instância Key Value ficará indisponível durante a atualização.",
  "keyvalue.freePlanNote":
    "Instâncias gratuitas não têm um disco persistente. Sempre que uma instância reinicia, todos os seus dados são perdidos. Só uma instância gratuita de Key Value pode estar ativa em cada workspace.",
  "keyvalue.reviewFreeDataLoss":
    "Instâncias gratuitas não têm persistência, então todos os dados existentes serão excluídos.",
  "keyvalue.persistenceFreeHint":
    "Instâncias gratuitas não têm um disco persistente, então a persistência fica desativada.",
  "keyvalue.reviewUpgradeCompute": "Fazer upgrade da computação",
  "keyvalue.restartConfirmDataLoss":
    "A persistência está desativada, então a reinicialização exclui todas as chaves de {name}. Isso não pode ser desfeito.",
  "keyvalue.restartConfirmDataLossUnknown":
    "O modo de persistência deste store é desconhecido. Se estiver desativada, a reinicialização exclui todas as chaves de {name}. Isso não pode ser desfeito.",
  "keyvalue.planPickerSuccess": "Atualizando o plano para {name}…",
  "keyvalue.planPickerError":
    "Não foi possível atualizar o plano. Tente novamente.",
  "keyvalue.maxmemoryTitle": "Política de maxmemory",
  "keyvalue.maxmemoryDescription":
    "Altere como as chaves são removidas quando o store atinge o limite de memória. A nova política se aplica ao store em execução, sem reinicialização.",
  "keyvalue.maxmemoryLabel": "Política de maxmemory",
  "keyvalue.maxmemoryEdit": "Editar política de maxmemory",
  "keyvalue.maxmemorySuccess":
    "Atualizando a política de maxmemory para {policy}…",
  "keyvalue.maxmemoryError":
    "Não foi possível atualizar a política de maxmemory. Tente novamente.",
  "keyvalue.persistenceTitle": "Modo de persistência",
  "keyvalue.persistenceDescription":
    "Mudar de modo reinicia o store e interrompe as conexões enquanto os dados são preparados. Alternar entre Journal + Snapshot e Somente snapshot preserva os dados. Passar para Desativada ou sair dela descarta todos os dados.",
  "keyvalue.persistenceLabel": "Modo de persistência",
  "keyvalue.persistenceEdit": "Editar modo de persistência",
  "keyvalue.persistenceSuccess":
    "Atualizando o modo de persistência para {mode}…",
  "keyvalue.persistenceConfirmTitle":
    "Excluir todos os dados e alterar a persistência?",
  "keyvalue.persistenceConfirmDescription":
    "Passar para Desativada ou sair dela exclui todos os dados de {name} e reinicia o store. Isso não pode ser desfeito.",
  "keyvalue.persistenceConfirmAction": "Excluir dados e alterar modo",
  "keyvalue.persistenceError":
    "Não foi possível atualizar o modo de persistência. Tente novamente.",
  "keyvalue.networkingTitle": "Rede",
  "keyvalue.networkingDescription":
    "Restrinja quais IPs de origem podem acessar o endpoint externo.",
  "keyvalue.networkingHint":
    "Salvar regras CIDR ativa o acesso externo para os IPs de origem correspondentes. Salvar uma lista vazia bloqueia as conexões externas. O acesso interno não muda.",
  "keyvalue.networkingHintRestart":
    "Salvar regras CIDR ativa o acesso externo para os IPs de origem correspondentes. Este store nunca teve acesso externo, então o primeiro salvamento o reinicia e as conexões caem por até um minuto. Salvar uma lista vazia bloqueia as conexões externas.",
  "keyvalue.networkingRestartConfirmTitle":
    "Excluir todos os dados e ativar o acesso externo?",
  "keyvalue.networkingRestartConfirmDescription":
    "Ativar o acesso externo reinicia {name} pela primeira vez. O modo de persistência dele é Desativada, então a reinicialização exclui todos os dados. Isso não pode ser desfeito.",
  "keyvalue.networkingRestartConfirmAction": "Excluir dados e salvar regras",
  "keyvalue.networkingInternalOnly":
    "As conexões externas estão desativadas. Salve uma ou mais regras de IP para ativar o acesso.",
  "keyvalue.networkingEmpty":
    "Nenhuma regra de IP. Salve uma lista vazia para bloquear as conexões externas.",
  "keyvalue.networkingAdd": "Adicionar",
  "keyvalue.networkingEntryDescription": "Descrição (opcional)",
  "keyvalue.networkingCIDR": "Novo bloco CIDR",
  "keyvalue.networkingCIDRRule": "Bloco CIDR da regra {number}",
  "keyvalue.networkingDescriptionLabel": "Descrição da nova regra",
  "keyvalue.networkingDescriptionRule": "Descrição da regra {number}",
  "keyvalue.networkingRemove": "Remover {cidr}",
  "keyvalue.networkingMoveUp": "Mover {cidr} para cima",
  "keyvalue.networkingMoveDown": "Mover {cidr} para baixo",
  "keyvalue.networkingInvalid":
    "Informe blocos CIDR IPv4 ou IPv6 válidos e únicos.",
  "keyvalue.networkingSave": "Salvar lista de permissões",
  "keyvalue.networkingSaved": "Lista de permissões atualizada.",
  "keyvalue.networkingError":
    "Não foi possível salvar a lista de permissões. Tente novamente.",
  "keyvalue.nameEdit": "Editar nome do Key Value",
  "keyvalue.nameDescription":
    "Altere o nome de exibição. O ID do Key Value e todos os detalhes de conexão permanecem os mesmos.",
  "keyvalue.nameSuccess": "Store Key Value renomeado para {name}.",
  "keyvalue.nameError":
    "Não foi possível renomear o store Key Value. Tente novamente.",
  "keyvalue.nameConflict":
    "Já existe um store Key Value com esse nome neste workspace.",
  "keyvalue.nameInvalid":
    "Informe um nome de até 100 caracteres, sem quebras de linha ou caracteres de controle.",
  // --- Sidebar and page headings (w3/m649) ---
  "keyvalue.navInfo": "Informações",
  "keyvalue.navLogs": "Logs",
  "keyvalue.navMetrics": "Métricas",
  "keyvalue.logsRangeLabel": "Intervalo de tempo",
  "keyvalue.logsLoading": "Carregando logs…",
  "keyvalue.logsEmptyTitle": "Nenhuma linha de log",
  "keyvalue.logsEmptyBody":
    "Nenhuma linha de log neste intervalo de tempo. O Valkey registra eventos do espaço de chaves, consultas lentas e mensagens de inicialização.",
  "keyvalue.fieldNameDescription":
    "Um nome único para sua instância Key Value.",
  "keyvalue.fieldPlanDescription":
    "Define a RAM disponível e o limite de conexões da instância.",
  "keyvalue.connectInternalTitle": "URL interna do Redis",
  "keyvalue.connectExternalTitle": "URL externa do Redis",
  "keyvalue.connectCliTitle": "Comando do Redis CLI",
  "keyvalue.connectExternalPending":
    "O acesso externo está sendo ativado: um certificado publicamente confiável está sendo emitido (geralmente leva alguns minutos). A URL externa e o comando da CLI conectam quando o armazenamento aceitar conexões TLS; até lá, ele só pode ser acessado pelos seus serviços, com a URL interna. Abra Conectar novamente para atualizar.",
};

export default ptKeyValue;
