const ptAgentEnvironment: Record<string, string> = {
  "agentEnvironment.title": "Agentes",
  "agentEnvironment.description":
    "Como as sessões de agente neste workspace acessam a rede e qual modelo usam. Vale para toda nova sessão.",
  "agentEnvironment.loadFailed":
    "Não foi possível carregar as configurações do agente.",
  "agentEnvironment.retry": "Tentar novamente",
  "agentEnvironment.readOnlyNote":
    "Somente administradores do workspace podem alterar as configurações do agente.",
  "agentEnvironment.networkTitle": "Acesso à rede",
  "agentEnvironment.networkDescription":
    "O GitHub e o provedor do modelo sempre são acessíveis. Escolha o que mais o sandbox do agente pode acessar.",
  "agentEnvironment.tierRegistriesTitle": "Registros de pacotes (recomendado)",
  "agentEnvironment.tierRegistriesDescription":
    "O agente pode instalar dependências do npm, PyPI, Go, Maven, crates, RubyGems, Docker Hub, Quay, GitHub Container Registry e Alpine, para conseguir fazer build e testar seu código.",
  "agentEnvironment.tierCustomTitle": "Personalizado",
  "agentEnvironment.tierCustomDescription":
    "Registros de pacotes mais os hostnames que você listar abaixo.",
  "agentEnvironment.tierFullTitle": "Internet completa",
  "agentEnvironment.tierFullDescription":
    "Qualquer site público via HTTP(S) pelo proxy de saída do bex. As chamadas diretas às APIs de provedores de modelo continuam bloqueadas (o modelo do próprio agente continua funcionando), e SSH e outros protocolos não HTTP não estão disponíveis.",
  "agentEnvironment.registryHostsSummary_one":
    "Registros de pacotes incluídos ({count} host)",
  "agentEnvironment.registryHostsSummary_many":
    "Registros de pacotes incluídos ({count} de hosts)",
  "agentEnvironment.registryHostsSummary_other":
    "Registros de pacotes incluídos ({count} hosts)",
  "agentEnvironment.hostsLabel": "Hostnames adicionais",
  "agentEnvironment.hostsHelp":
    "Um hostname por linha, até {max}. Somente nomes exatos: sem esquema, porta, caminho nem curinga.",
  "agentEnvironment.hostsError.too_many_entries":
    "Liste no máximo {max} hostnames.",
  "agentEnvironment.hostsError.empty": "Os hostnames não podem ficar vazios.",
  "agentEnvironment.hostsError.whitespace": '"{entry}" tem espaços ao redor.',
  "agentEnvironment.hostsError.not_a_hostname":
    '"{entry}" não é um hostname exato. Use um nome como api.example.com, sem esquema, porta, caminho nem curinga.',
  "agentEnvironment.hostsError.ip_literal":
    '"{entry}" é um endereço IP. Use um hostname.',
  "agentEnvironment.hostsError.private_name":
    '"{entry}" é um nome privado ou local do cluster e não pode ser permitido.',
  "agentEnvironment.hostsError.already_baseline":
    '"{entry}" já é acessível (ou acessível somente pelo proxy do modelo). Remova-o da lista.',
  "agentEnvironment.hostsError.duplicate":
    '"{entry}" aparece mais de uma vez na lista.',
  "agentEnvironment.hostsError.invalid": "A lista de hostnames é inválida.",
  "agentEnvironment.modelLabel": "Modelo padrão",
  "agentEnvironment.modelPlaceholder": "Padrão do provedor",
  "agentEnvironment.modelHelp":
    "ID do modelo que as novas sessões usam, como claude-sonnet-4-5. Deixe vazio para usar o padrão do provedor.",
  "agentEnvironment.modelPlatformDefault": "Padrão da plataforma ({model})",
  "agentEnvironment.modelCatalogHelp":
    "Novas sessões e automações que não indicam um modelo usam este. Os membros ainda podem escolher outro modelo do catálogo da plataforma para uma sessão.",
  "agentEnvironment.modelInvalid":
    "Use um ID de modelo sem espaços (no máximo 255 caracteres).",
  "agentEnvironment.modelNotOfferedError":
    "O modelo da plataforma não oferece {model}. Escolha um da lista.",
  "agentEnvironment.templateLabel": "Sandbox padrão",
  "agentEnvironment.templateHelp":
    "Novas sessões e automações que não indicam um sandbox rodam neste. Vale para as sessões iniciadas depois; os membros ainda podem escolher outro para uma sessão.",
  "agentEnvironment.templateInvalidError":
    "{template} não é um template de sandbox. Escolha um destes: {templates}.",
  "agentEnvironment.tierInvalid":
    "Essa opção de acesso à rede não é compatível.",
  "agentEnvironment.forbidden":
    "Somente administradores do workspace podem alterar as configurações do agente.",
  "agentEnvironment.saveFailed":
    "Não foi possível salvar as configurações do agente. Tente novamente.",
  "agentEnvironment.saveFailedReason":
    "Não foi possível salvar as configurações do agente: {reason}",
  "agentEnvironment.save": "Salvar",
  "agentEnvironment.saved": "Configurações do agente salvas",
  "agentEnvironment.modelKeyTitle": "Provedor do modelo",
  "agentEnvironment.modelKeyDescription":
    "As sessões de agente usam o modelo fornecido pelo bex, a menos que o workspace adicione a própria chave de provedor. Com a sua chave, as sessões chamam diretamente o seu provedor e o bex cobra apenas a computação do sandbox.",
  "agentEnvironment.modelSourceLabel": "Origem do modelo:",
  "agentEnvironment.modelSourcePlatform":
    "Fornecido pelo bex (cobrado ao custo do provedor do modelo + 30%)",
  "agentEnvironment.modelSourceByo":
    "Sua própria chave (sem cobrança de tokens pelo bex)",
  "agentEnvironment.modelSourceNone":
    "Nenhuma: adicione uma chave de provedor para iniciar sessões de agente",
  "agentEnvironment.modelKeyLabel": "Chave de API do provedor",
  "agentEnvironment.modelKeyReplaceLabel":
    "Substituir chave de API do provedor",
  "agentEnvironment.modelKeyPlaceholder": "sk-ant-…",
  "agentEnvironment.modelKeyPlaceholderSet":
    "Há uma chave salva; insira uma nova para substituí-la",
  "agentEnvironment.modelKeyHelp":
    "Somente gravação: a chave é armazenada com segurança e nunca é exibida novamente.",
  "agentEnvironment.modelKeySave": "Salvar chave",
  "agentEnvironment.modelKeyClear": "Remover chave",
  "agentEnvironment.modelKeyClearTitle":
    "Remover a chave do provedor do modelo?",
  "agentEnvironment.modelKeyClearBody":
    "As sessões de agente deixam de usar esta chave a partir da próxima requisição ao modelo. A chave não pode ser exibida novamente, então será preciso colá-la para restaurá-la.",
  "agentEnvironment.modelKeyClearConfirm": "Remover chave",
  "agentEnvironment.modelKeySaved": "Chave do modelo salva",
  "agentEnvironment.modelKeyCleared": "Chave do modelo removida",
  "agentEnvironment.modelKeyInvalid":
    "Insira a chave sem espaços (no máximo 4.096 caracteres).",
  "agentEnvironment.modelKeySaveFailed":
    "Não foi possível salvar a chave do modelo. Tente novamente.",
  "agentEnvironment.spendTitle": "Gastos com o modelo do agente",
  "agentEnvironment.spendPricing":
    "Cobrado ao custo do provedor do modelo + 30%. O limite interrompe novas requisições ao modelo pelo restante do mês.",
  "agentEnvironment.spendSummary": "{used} de {cap} neste mês",
  "agentEnvironment.spendSummaryCeiling":
    "{used} de {cap} além dos créditos de faturamento, {total} neste mês",
  "agentEnvironment.spendMeterValue": "{used} de {cap}",
  "agentEnvironment.spendUnavailable":
    "Os gastos não estão disponíveis no momento.",
  "agentEnvironment.spendTierNextCharge":
    "Nível de confiança {tier}: os créditos de faturamento pagam primeiro os gastos com o modelo do agente; seu cartão é cobrado quando o gasto restante chegar a {amount}.",
  "agentEnvironment.spendTierNextChargeCredit":
    "Nível de confiança {tier}: os créditos de faturamento cobrem os primeiros {credit} de gastos com o modelo do agente neste período de faturamento; seu cartão é cobrado quando o gasto além deles chegar a {amount}.",
  "agentEnvironment.spendTierMonthEnd":
    "Nível de confiança {tier}: os gastos com o modelo do agente são cobrados no fim do mês.",
  "agentEnvironment.spendTierNoCharge":
    "Nível de confiança {tier}: os gastos com o modelo do agente não são cobrados em um cartão no meio do ciclo.",
  "agentEnvironment.spendTierNew":
    "Workspaces novos são cobrados quando os gastos com o modelo do agente, além de eventuais créditos de faturamento, chegam a {amount}: o cartão é cobrado nesse momento, as sessões continuam em execução assim que a cobrança é concluída, e o limite sobe para o teto do seu plano.",
  "agentEnvironment.spendTierLocked":
    "Um pagamento falho ou contestado limita este workspace; regularize-o em Faturamento para remover o limite.",
  "agentEnvironment.spendCapLabel": "Limite de gastos mensal (USD)",
  "agentEnvironment.spendCapSave": "Salvar limite",
  "agentEnvironment.spendCapReset": "Restaurar padrão do plano",
  "agentEnvironment.spendCapHelp":
    "Padrão do plano: {plan}. Administradores podem definir até {max}.",
  "agentEnvironment.spendCapInvalid":
    "Insira um valor maior que $0 e de no máximo {max}.",
  "agentEnvironment.spendCapSaved": "Limite de gastos salvo",
  "agentEnvironment.spendCapResetDone":
    "Limite de gastos restaurado para o padrão do plano",
  "agentEnvironment.spendCapSaveFailed":
    "Não foi possível salvar o limite de gastos. Tente novamente.",
  "agentEnvironment.secrets.title": "Segredos do agente",
  "agentEnvironment.secrets.description":
    "Chaves de API e tokens que uma sessão pode receber como variáveis de ambiente. Os valores são somente de gravação: ninguém consegue lê-los de volta e eles são ocultados nas transcrições.",
  "agentEnvironment.secrets.loadFailed":
    "Não foi possível carregar os segredos do agente.",
  "agentEnvironment.secrets.empty": "Nenhum segredo do agente ainda.",
  "agentEnvironment.secrets.deleteLabel": "Excluir {name}",
  "agentEnvironment.secrets.deleteTitle": "Excluir {name}?",
  "agentEnvironment.secrets.deleteBody":
    "As sessões que usam este segredo falham no próximo turno até que ele seja definido novamente.",
  "agentEnvironment.secrets.deleteConfirm": "Excluir segredo",
  "agentEnvironment.secrets.nameLabel": "Nome do segredo",
  "agentEnvironment.secrets.namePlaceholder": "STRIPE_API_KEY",
  "agentEnvironment.secrets.valueLabel": "Valor do segredo",
  "agentEnvironment.secrets.valuePlaceholder": "Valor",
  "agentEnvironment.secrets.save": "Salvar",
  "agentEnvironment.secrets.help":
    "Salvar um nome existente substitui o valor dele. As sessões recebem as alterações a partir do próximo turno.",
  "agentEnvironment.secrets.readOnly":
    "Somente administradores do workspace podem adicionar, alterar ou excluir segredos do agente.",
  "agentEnvironment.secrets.saved": "{name} salvo",
  "agentEnvironment.secrets.deleted": "{name} excluído",
  "agentEnvironment.secrets.nameInvalid":
    "Use letras, dígitos e _, começando com uma letra ou _ (no máximo 128).",
  "agentEnvironment.secrets.nameReserved":
    "O bex define essa variável de ambiente por conta própria, então um segredo não pode usar esse nome.",
  "agentEnvironment.secrets.valueRequired": "Insira um valor.",
  "agentEnvironment.secrets.valueInvalid":
    "Um valor pode ter no máximo 32 KiB.",
  "agentEnvironment.secrets.limitExceeded":
    "Isso atingiu o limite de segredos do agente.",
  "agentEnvironment.secrets.notFound":
    "Este segredo não existe mais; alguém pode tê-lo excluído agora há pouco.",
  "agentEnvironment.secrets.unavailable":
    "Os segredos do agente não estão disponíveis nesta instalação.",
  "agentEnvironment.secrets.forbidden":
    "Somente administradores do workspace podem alterar os segredos do agente.",
  "agentEnvironment.secrets.saveFailed":
    "Não foi possível salvar a alteração. Tente novamente.",
  "agentEnvironment.secrets.valueKeepPlaceholder": "Manter o valor atual",
  "agentEnvironment.secrets.editLabel": "Editar {name}",
  "agentEnvironment.secrets.scopeLabel": "Escopo",
  "agentEnvironment.secrets.scopeWorkspace": "Todas as sessões",
  "agentEnvironment.secrets.scopeRepo": "Um repositório",
  "agentEnvironment.secrets.scopeExplicit": "Somente quando selecionado",
  "agentEnvironment.secrets.scopeBadgeRepo": "Repositório: {repo}",
  "agentEnvironment.secrets.repoLabel": "Repositório",
  "agentEnvironment.secrets.repoPlaceholder": "owner/name",
  "agentEnvironment.secrets.repoEmpty":
    "Nenhum repositório conectado corresponde.",
  "agentEnvironment.secrets.repoInvalid":
    "Insira o repositório como owner/name.",
  "agentEnvironment.repoEnvs.title": "Ambientes de repositório",
  "agentEnvironment.repoEnvs.description":
    "Como as sessões de agente preparam cada repositório. As etapas de configuração são executadas em ordem a partir da raiz do repositório antes de o agente de cada sessão iniciar, com os segredos da sessão. As verificações são os comandos que o agente executa antes de entregar, como lint e testes.",
  "agentEnvironment.repoEnvs.loadFailed":
    "Não foi possível carregar os ambientes de repositório.",
  "agentEnvironment.repoEnvs.emptyList":
    "Nenhum ambiente de repositório ainda.",
  "agentEnvironment.repoEnvs.setupSummary": "Configuração: {names}",
  "agentEnvironment.repoEnvs.checksSummary": "Verificações: {names}",
  "agentEnvironment.repoEnvs.noSetup": "Sem etapas de configuração",
  "agentEnvironment.repoEnvs.noChecks": "Sem verificações",
  "agentEnvironment.repoEnvs.noEnvironmentSummary":
    "Sem ambiente · as sessões começam a partir de um clone dele",
  "agentEnvironment.repoEnvs.editLabel": "Editar {repo}",
  "agentEnvironment.repoEnvs.viewLabel": "Ver {repo}",
  "agentEnvironment.repoEnvs.deleteLabel": "Excluir o ambiente de {repo}",
  "agentEnvironment.repoEnvs.deleteTitle": "Excluir o ambiente de {repo}?",
  "agentEnvironment.repoEnvs.deleteBody":
    "A partir do próximo turno, as sessões deste repositório começam sem as etapas de configuração e as verificações dele.",
  "agentEnvironment.repoEnvs.deleteConfirm": "Excluir ambiente",
  "agentEnvironment.repoEnvs.add": "Adicionar ambiente",
  "agentEnvironment.repoEnvs.help":
    "Salvar substitui o ambiente inteiro do repositório. As sessões recebem as alterações a partir do próximo turno.",
  "agentEnvironment.repoEnvs.readOnly":
    "Somente administradores do workspace podem adicionar, alterar ou excluir ambientes de repositório.",
  "agentEnvironment.repoEnvs.saved": "Ambiente de {repo} salvo",
  "agentEnvironment.repoEnvs.deleted": "Ambiente de {repo} excluído",
  "agentEnvironment.repoEnvs.createTitle": "Adicionar ambiente de repositório",
  "agentEnvironment.repoEnvs.editTitle": "Editar {repo}",
  "agentEnvironment.repoEnvs.dialogDescription":
    "As etapas de configuração são executadas em ordem a partir da raiz do repositório antes de o agente de cada sessão iniciar, com os segredos da sessão. Uma etapa com falha encerra o turno antes de o agente iniciar. As verificações são o que o agente executa antes de entregar.",
  "agentEnvironment.repoEnvs.repoLabel": "Repositório",
  "agentEnvironment.repoEnvs.repoPlaceholder": "owner/name",
  "agentEnvironment.repoEnvs.repoEmpty":
    "Nenhum repositório conectado corresponde.",
  "agentEnvironment.repoEnvs.setupTitle": "Etapas de configuração",
  "agentEnvironment.repoEnvs.setupHint":
    "Instale ferramentas e dependências. Cada etapa é executada com bash, em ordem; no máximo 10 etapas, de 10 minutos cada.",
  "agentEnvironment.repoEnvs.checksTitle": "Verificações",
  "agentEnvironment.repoEnvs.checksHint":
    "Comandos como lint, teste e build. O agente executa cada um a partir da raiz do repositório antes de entregar e informa os resultados; o bex não os executa por conta própria. No máximo 10.",
  "agentEnvironment.repoEnvs.addSetup": "Adicionar etapa de configuração",
  "agentEnvironment.repoEnvs.addCheck": "Adicionar verificação",
  "agentEnvironment.repoEnvs.setupNameLabel":
    "Nome da etapa de configuração {position}",
  "agentEnvironment.repoEnvs.setupRunLabel":
    "Comando da etapa de configuração {position}",
  "agentEnvironment.repoEnvs.setupMoveUp":
    "Mover a etapa de configuração {position} para cima",
  "agentEnvironment.repoEnvs.setupMoveDown":
    "Mover a etapa de configuração {position} para baixo",
  "agentEnvironment.repoEnvs.setupRemove":
    "Remover a etapa de configuração {position}",
  "agentEnvironment.repoEnvs.checkNameLabel": "Nome da verificação {position}",
  "agentEnvironment.repoEnvs.checkRunLabel":
    "Comando da verificação {position}",
  "agentEnvironment.repoEnvs.checkMoveUp":
    "Mover a verificação {position} para cima",
  "agentEnvironment.repoEnvs.checkMoveDown":
    "Mover a verificação {position} para baixo",
  "agentEnvironment.repoEnvs.checkRemove": "Remover a verificação {position}",
  "agentEnvironment.repoEnvs.setupNamePlaceholder": "deps",
  "agentEnvironment.repoEnvs.setupRunPlaceholder": "npm ci",
  "agentEnvironment.repoEnvs.checkNamePlaceholder": "test",
  "agentEnvironment.repoEnvs.checkRunPlaceholder": "npm test",
  "agentEnvironment.repoEnvs.close": "Fechar",
  "agentEnvironment.repoEnvs.cancel": "Cancelar",
  "agentEnvironment.repoEnvs.save": "Salvar",
  "agentEnvironment.repoEnvs.nameRequired": "Insira um nome.",
  "agentEnvironment.repoEnvs.nameInvalid":
    "Um nome começa com uma letra ou dígito e usa letras, dígitos, espaços, '.', '_' ou '-' (no máximo 64).",
  "agentEnvironment.repoEnvs.nameDuplicate":
    "Outra linha desta lista já usa este nome.",
  "agentEnvironment.repoEnvs.runRequired": "Insira um comando.",
  "agentEnvironment.repoEnvs.setupRunTooLong":
    "Um comando de configuração pode ter no máximo 8 KiB.",
  "agentEnvironment.repoEnvs.checkRunTooLong":
    "Um comando de verificação pode ter no máximo 2 KiB.",
  "agentEnvironment.repoEnvs.setupTooMany":
    "Um ambiente pode ter no máximo 10 etapas de configuração.",
  "agentEnvironment.repoEnvs.checksTooMany":
    "Um ambiente pode ter no máximo 10 verificações.",
  "agentEnvironment.repoEnvs.environmentEmpty":
    "Adicione pelo menos uma etapa de configuração ou verificação. Para remover todas, exclua o ambiente.",
  "agentEnvironment.repoEnvs.environmentTooLarge":
    "Os comandos de um ambiente totalizam no máximo 64 KiB. Encurte um comando para salvar.",
  "agentEnvironment.repoEnvs.repoInvalid":
    "Insira o repositório como owner/name.",
  "agentEnvironment.repoEnvs.repoExists":
    "Este repositório já tem um ambiente. Edite-o pela lista.",
  "agentEnvironment.repoEnvs.setupRefused":
    "Uma etapa de configuração foi recusada. Verifique se cada nome é válido e único e se cada comando tem no máximo 8 KiB.",
  "agentEnvironment.repoEnvs.checksRefused":
    "Uma verificação foi recusada. Verifique se cada nome é válido e único e se cada comando tem no máximo 2 KiB.",
  "agentEnvironment.repoEnvs.invalid":
    "Este ambiente foi recusado. Verifique o repositório, as etapas de configuração e as verificações.",
  "agentEnvironment.repoEnvs.limitExceeded":
    "Este workspace atingiu o limite de 50 ambientes de repositório. Exclua um para adicionar outro.",
  "agentEnvironment.repoEnvs.notFound":
    "Este repositório não tem mais um ambiente; alguém pode tê-lo excluído agora há pouco.",
  "agentEnvironment.repoEnvs.unavailable":
    "Os ambientes de repositório não estão disponíveis nesta instalação.",
  "agentEnvironment.repoEnvs.forbidden":
    "Somente administradores do workspace podem alterar os ambientes de repositório.",
  "agentEnvironment.repoEnvs.saveFailed":
    "Não foi possível salvar a alteração. Tente novamente.",
  "agentEnvironment.repoEnvs.builds.status.queued": "Na fila",
  "agentEnvironment.repoEnvs.builds.status.building": "Em build",
  "agentEnvironment.repoEnvs.builds.status.success": "Pronto",
  "agentEnvironment.repoEnvs.builds.status.failed": "Falhou",
  "agentEnvironment.repoEnvs.builds.status.cancelled": "Cancelado",
  "agentEnvironment.repoEnvs.builds.trigger.environmentSaved":
    "Etapas de configuração alteradas",
  "agentEnvironment.repoEnvs.builds.trigger.secretChanged":
    "Segredo do repositório alterado",
  "agentEnvironment.repoEnvs.builds.trigger.manual": "Build manual",
  "agentEnvironment.repoEnvs.builds.trigger.refresh": "Atualização diária",
  "agentEnvironment.repoEnvs.builds.trigger.firstUse": "Primeira sessão",
  "agentEnvironment.repoEnvs.builds.failure.setupFailed":
    "Uma etapa de configuração falhou.",
  "agentEnvironment.repoEnvs.builds.failure.stepTimeout":
    "Uma etapa de configuração ultrapassou o limite de 3 horas.",
  "agentEnvironment.repoEnvs.builds.failure.buildTimeout":
    "O build ultrapassou o limite de 3 horas.",
  "agentEnvironment.repoEnvs.builds.failure.checkoutFailed":
    "Não foi possível fazer o checkout da branch padrão do repositório.",
  "agentEnvironment.repoEnvs.builds.failure.storageLimitReached":
    "O snapshot ultrapassaria o limite de armazenamento de sandbox deste workspace.",
  "agentEnvironment.repoEnvs.builds.failure.internalError":
    "O bex não conseguiu concluir o build do lado dele. Tente novamente.",
  "agentEnvironment.repoEnvs.builds.failure.unknown": "O build falhou.",
  "agentEnvironment.repoEnvs.builds.title": "Builds de {repo}",
  "agentEnvironment.repoEnvs.builds.openLabel": "Builds de {repo}",
  "agentEnvironment.repoEnvs.builds.description":
    "As sessões começam a partir do build bem-sucedido mais recente cujas etapas de configuração correspondem às atuais. Quando nenhum corresponde, elas executam as etapas de configuração no início de cada turno.",
  "agentEnvironment.repoEnvs.builds.buildNow": "Fazer build agora",
  "agentEnvironment.repoEnvs.builds.snapshotNote":
    "Os arquivos que as etapas de configuração gravam ficam no snapshot, então não grave credenciais em arquivos. Os segredos chegam às etapas como variáveis de ambiente, que não são mantidas.",
  "agentEnvironment.repoEnvs.builds.readOnly":
    "Somente administradores do workspace podem iniciar um build.",
  "agentEnvironment.repoEnvs.builds.forbidden":
    "Somente administradores do workspace podem iniciar um build.",
  "agentEnvironment.repoEnvs.builds.queued": "Build de {repo} enfileirado",
  "agentEnvironment.repoEnvs.builds.rateLimited":
    "Este repositório já iniciou 12 builds nas últimas 24 horas. Tente novamente mais tarde.",
  "agentEnvironment.repoEnvs.builds.rateLimitedUntil":
    "Este repositório já iniciou 12 builds nas últimas 24 horas. O próximo build pode começar em {time}.",
  "agentEnvironment.repoEnvs.builds.unavailable":
    "Os builds de ambiente não estão disponíveis neste deployment.",
  "agentEnvironment.repoEnvs.builds.buildFailed":
    "Não foi possível iniciar o build. Tente novamente.",
  "agentEnvironment.repoEnvs.builds.loadFailed":
    "Não foi possível carregar os builds.",
  "agentEnvironment.repoEnvs.builds.none": "Nenhum build ainda.",
  "agentEnvironment.repoEnvs.builds.noneLog":
    "Este repositório ainda não passou por build. Fazer build agora o clona, executa as etapas de configuração, se houver, e mantém o resultado como um snapshot.",
  "agentEnvironment.repoEnvs.builds.historyLabel": "Histórico de builds",
  "agentEnvironment.repoEnvs.builds.logTitle": "Log do build",
  "agentEnvironment.repoEnvs.builds.logFailed":
    "Não foi possível carregar o log deste build.",
  "agentEnvironment.repoEnvs.builds.took": "levou {duration}",
  "agentEnvironment.repoEnvs.builds.imageRemoved": "snapshot removido",
  "agentEnvironment.repoEnvs.builds.notBuilt": "Ainda sem build",
  "agentEnvironment.repoEnvs.builds.noSteps.queued":
    "Este build está aguardando para começar. Os builds compartilham com as sessões o limite de sandbox de agentes do workspace.",
  "agentEnvironment.repoEnvs.builds.noSteps.building":
    "As etapas de configuração estão em execução. O log delas aparece aqui quando o build terminar.",
  "agentEnvironment.repoEnvs.builds.noSteps.success":
    "Este build não executou etapas de configuração: o snapshot dele é um clone do repositório.",
  "agentEnvironment.repoEnvs.builds.noSteps.cancelled":
    "Este build foi cancelado: um build mais novo o substituiu, ou o ambiente dele foi excluído ou não tem mais etapas de configuração.",
  "agentEnvironment.repoEnvs.builds.noSteps.failed":
    "Nenhuma etapa de configuração foi executada.",
  "agentEnvironment.repoEnvs.builds.noSteps.other":
    "Este build não registrou nenhuma etapa.",
  "agentEnvironment.repoEnvs.builds.stepExit": "saída {code}",
  "agentEnvironment.repoEnvs.builds.stepKilled": "interrompida",
  "agentEnvironment.repoEnvs.builds.noOutput": "Sem saída.",
  "agentEnvironment.skills.title": "Skills do agente",
  "agentEnvironment.skills.description":
    "Instruções reutilizáveis que toda sessão de agente neste workspace recebe, como arquivos SKILL.md. O agente aplica uma skill quando ela se encaixa na tarefa, ou somente quando solicitado.",
  "agentEnvironment.skills.loadFailed":
    "Não foi possível carregar as skills do agente.",
  "agentEnvironment.skills.empty": "Nenhuma skill do agente ainda.",
  "agentEnvironment.skills.onlyWhenAsked": "Somente quando solicitado",
  "agentEnvironment.skills.enabledLabel": "Ativar {name}",
  "agentEnvironment.skills.editLabel": "Editar {name}",
  "agentEnvironment.skills.viewLabel": "Ver {name}",
  "agentEnvironment.skills.exportLabel": "Baixar {name} como SKILL.md",
  "agentEnvironment.skills.deleteLabel": "Excluir {name}",
  "agentEnvironment.skills.deleteTitle": "Excluir a skill {name}?",
  "agentEnvironment.skills.deleteBody":
    "Os novos turnos do agente deixam de recebê-la. As sessões que já foram executadas mantêm a transcrição.",
  "agentEnvironment.skills.deleteConfirm": "Excluir skill",
  "agentEnvironment.skills.new": "Nova skill",
  "agentEnvironment.skills.import": "Importar SKILL.md",
  "agentEnvironment.skills.help":
    "Membros podem usar skills; somente administradores podem adicioná-las ou alterá-las.",
  "agentEnvironment.skills.readOnly":
    "Somente administradores do workspace podem adicionar ou alterar skills do agente.",
  "agentEnvironment.skills.createTitle": "Nova skill",
  "agentEnvironment.skills.editTitle": "Editar {name}",
  "agentEnvironment.skills.viewTitle": "{name}",
  "agentEnvironment.skills.dialogDescription":
    "O agente lê a descrição para decidir quando a skill se aplica e segue as instruções quando ela se aplica.",
  "agentEnvironment.skills.nameLabel": "Nome",
  "agentEnvironment.skills.namePlaceholder": "run-integration-tests",
  "agentEnvironment.skills.descriptionLabel": "Descrição",
  "agentEnvironment.skills.descriptionPlaceholder":
    "Quando usar esta skill, em uma linha",
  "agentEnvironment.skills.onlyWhenAskedLabel": "Somente quando eu pedir",
  "agentEnvironment.skills.onlyWhenAskedHint":
    "Invoque-a pelo composer ou com @skills:name em um prompt.",
  "agentEnvironment.skills.bodyLabel": "Instruções",
  "agentEnvironment.skills.bodyPlaceholder":
    "Etapas que o agente segue, em Markdown.",
  "agentEnvironment.skills.contentLabel": "SKILL.md",
  "agentEnvironment.skills.editAsFile": "Editar como SKILL.md",
  "agentEnvironment.skills.editAsFields": "Editar campos",
  "agentEnvironment.skills.history.tab": "Histórico de versões",
  "agentEnvironment.skills.history.editTab": "Editar",
  "agentEnvironment.skills.history.current": "Atual",
  "agentEnvironment.skills.history.changes": "Alterações",
  "agentEnvironment.skills.history.content": "Conteúdo",
  "agentEnvironment.skills.history.load": "Carregar no editor",
  "agentEnvironment.skills.history.loadMore": "Carregar mais",
  "agentEnvironment.skills.history.noChanges": "Esta versão não alterou nada.",
  "agentEnvironment.skills.history.loadFailed":
    "Não foi possível carregar o histórico de versões.",
  "agentEnvironment.skills.history.versionFailed":
    "Não foi possível carregar esta versão.",
  "agentEnvironment.skills.history.loadedNotice":
    "Versão {version} carregada. Salve para mantê-la como uma nova versão.",
  "agentEnvironment.skills.viewTab": "Pré-visualização",
  "agentEnvironment.skills.save": "Salvar skill",
  "agentEnvironment.skills.cancel": "Cancelar",
  "agentEnvironment.skills.close": "Fechar",
  "agentEnvironment.skills.saved": "{name} salva",
  "agentEnvironment.skills.deleted": "{name} excluída",
  "agentEnvironment.skills.readFailed":
    "Não foi possível abrir a skill. Tente novamente.",
  "agentEnvironment.skills.importFailed": "Não foi possível ler esse arquivo.",
  "agentEnvironment.skills.nameRequired": "Insira um nome.",
  "agentEnvironment.skills.nameInvalid":
    "Use letras minúsculas, dígitos e hifens simples, até 64 caracteres.",
  "agentEnvironment.skills.descriptionRequired":
    "Insira uma descrição de uma linha.",
  "agentEnvironment.skills.descriptionInvalid":
    "Mantenha a descrição em uma linha de no máximo 1.024 caracteres.",
  "agentEnvironment.skills.bodyInvalid":
    "As instruções são limitadas a 64 KiB.",
  "agentEnvironment.skills.invalid":
    "A skill não é válida. Verifique o nome, a descrição e as instruções.",
  "agentEnvironment.skills.limitExceeded":
    "Isso atingiu um limite de skills do agente (100 por workspace, 1 MiB ativadas no total).",
  "agentEnvironment.skills.conflict":
    "Esta skill mudou desde que você a abriu, ou o nome já está em uso. Feche e abra novamente para ver a versão mais recente.",
  "agentEnvironment.skills.notFound": "Essa skill não existe mais.",
  "agentEnvironment.skills.unavailable":
    "As skills do agente não estão disponíveis nesta instalação.",
  "agentEnvironment.skills.forbidden":
    "Somente administradores do workspace podem alterar as skills do agente.",
  "agentEnvironment.skills.saveFailed":
    "Não foi possível salvar a alteração. Tente novamente.",
  "agentEnvironment.agentsTitle": "Agentes disponíveis",
  "agentEnvironment.agentsDescription":
    "Escolha com quais agentes os membros podem iniciar sessões. As sessões em execução continuam rodando quando você desativa um agente.",
  "agentEnvironment.agentsDataUseNote":
    "O provedor do modelo pode treinar com o que as sessões enviam.",
  "agentEnvironment.agentsDataUseTitle": "Ativar {agent}?",
  "agentEnvironment.agentsDataUseBody":
    "O provedor do modelo deste agente pode usar os prompts, o código, os arquivos e o contexto que as sessões enviam, e as respostas que recebem, para treinar seus modelos. Ao ativá-lo, fica registrado que você, como administrador, reconhece isso em nome do workspace.",
  "agentEnvironment.agentsDataUseConfirm": "Reconhecer e ativar",
  "agentEnvironment.agentsSaved": "Agentes disponíveis atualizados",
  "agentEnvironment.agentsSaveFailed":
    "Não foi possível atualizar os agentes disponíveis. Tente novamente.",
  "agentEnvironment.githubCliLabel": "GitHub CLI (gh)",
  "agentEnvironment.githubCliHelp":
    "Desativado, o gh deixa de estar disponível em todas as sessões de agente deste workspace, inclusive nas que estão em execução; os pushes do Git para o branch da sessão e as ferramentas de pull request do bex continuam funcionando.",
  "agentEnvironment.githubCliTurnedOn":
    "GitHub CLI ativado para as sessões de agente",
  "agentEnvironment.githubCliTurnedOff":
    "GitHub CLI desativado para as sessões de agente",
  "agentEnvironment.githubCliSaveFailed":
    "Não foi possível alterar a configuração do GitHub CLI. Tente novamente.",
  "agentEnvironment.githubCliMandatoryLabel":
    "Tornar a desativação obrigatória",
  "agentEnvironment.githubCliMandatoryHelp":
    "Vale enquanto o GitHub CLI está desativado: nenhuma automação ou sessão pode então reativar o gh.",
  "agentEnvironment.githubCliMandatoryTurnedOn":
    "A desativação do GitHub CLI agora é obrigatória",
  "agentEnvironment.githubCliMandatoryTurnedOff":
    "A desativação do GitHub CLI não é mais obrigatória",
  "agentEnvironment.githubCliMandatorySaveFailed":
    "Não foi possível alterar se a desativação do GitHub CLI é obrigatória. Tente novamente.",
  "agentEnvironment.githubCliAutomationsLabel": "GitHub CLI para automações",
  "agentEnvironment.githubCliAutomationsHelp":
    "O gh das sessões que as automações iniciam, a menos que uma automação defina o próprio. “Herdar” segue a chave acima.",
  "agentEnvironment.githubCliAutomationsInherited":
    "As automações agora herdam a configuração do GitHub CLI",
  "agentEnvironment.githubCliAutomationsTurnedOn":
    "GitHub CLI ativado para as automações",
  "agentEnvironment.githubCliAutomationsTurnedOff":
    "GitHub CLI desativado para as automações",
  "agentEnvironment.githubCliAutomationsSaveFailed":
    "Não foi possível alterar o GitHub CLI das automações. Tente novamente.",
  "agentEnvironment.githubCliAutomationsLocked":
    "A desativação do GitHub CLI é obrigatória, então as automações não podem ativar o gh.",
  "agentEnvironment.modelsTitle": "Modelos que os membros podem escolher",
  "agentEnvironment.modelsDescription":
    "Escolha quais modelos da plataforma os membros podem usar em sessões, mensagens e automações: todos, ou só alguns, por modelo ou por provedor. Uma sessão ou automação que já usa um modelo que você desativar passa para o modelo padrão a partir do próximo turno.",
  "agentEnvironment.modelsDefaultLocked":
    "O modelo padrão da plataforma fica sempre ativado, porque as sessões recorrem a ele.",
  "agentEnvironment.modelsNew": "Novo no catálogo",
  "agentEnvironment.modelsTurnedOn": "{model} ativado para os membros",
  "agentEnvironment.modelsTurnedOff": "{model} desativado para os membros",
  "agentEnvironment.modelsInvalid":
    "Não foi possível atualizar os modelos: o modelo padrão da plataforma precisa continuar ativado, e a lista só pode incluir modelos do catálogo da plataforma. Recarregue a página para ver o catálogo atual.",
  "agentEnvironment.modelsSaveFailed":
    "Não foi possível atualizar os modelos que os membros podem escolher. Tente novamente.",
  "agentEnvironment.modelsFilterLabel":
    "Filtrar os modelos que os membros podem escolher",
  "agentEnvironment.modelsAll": "Todos",
  "agentEnvironment.modelsByModel": "Por modelo",
  "agentEnvironment.modelsByProvider": "Por provedor",
  "agentEnvironment.modelsAllHelp":
    "Os membros podem escolher qualquer modelo da plataforma, inclusive os que a plataforma adicionar mais tarde. Para desativar modelos, filtre por modelo ou por provedor.",
  "agentEnvironment.modelsByModelHelp":
    "Os membros só podem escolher os modelos que você ativar aqui. Um modelo que a plataforma adicionar mais tarde fica desativado até você ativá-lo, mesmo que todos os modelos daqui estejam ativados.",
  "agentEnvironment.modelsByProviderHelp":
    "Os membros podem escolher qualquer modelo dos provedores que você permitir, inclusive os que a plataforma adicionar mais tarde. Os modelos de outros provedores ficam desativados.",
  "agentEnvironment.modelsProviderDefault":
    "{model} (o padrão, sempre ativado)",
  "agentEnvironment.modelsProviderLastLocked":
    "Pelo menos um provedor continua permitido. Para oferecer só o modelo padrão, filtre por modelo.",
  "agentEnvironment.modelsProviderTurnedOn":
    "Modelos de {provider} ativados para os membros",
  "agentEnvironment.modelsProviderTurnedOff":
    "Modelos de {provider} desativados para os membros",
  "agentEnvironment.modelsAllowedAll":
    "Agora os membros escolhem entre todos os modelos, inclusive os que a plataforma adicionar mais tarde",
  "agentEnvironment.modelsFilteredByProvider":
    "Agora os membros escolhem entre os modelos dos provedores que você permite",
  "agentEnvironment.modelsFilteredByModel":
    "Agora os membros escolhem entre os modelos que você permite",
  "agentEnvironment.modelsProvidersInvalid":
    "Não foi possível atualizar os provedores: a lista precisa incluir pelo menos um provedor do catálogo da plataforma. Recarregue a página para ver o catálogo atual.",
  "agentEnvironment.modelsAllowAllInvalid":
    "Não foi possível alterar os modelos que os membros podem escolher: este workspace não usa mais o catálogo de modelos da plataforma. Recarregue a página para ver as configurações atuais.",
  "agentEnvironment.modelOffOption": "{model} (desativado)",
  "agentEnvironment.modelDefaultOffNote":
    "{model} está desativado, então sessões e automações que não indicam um modelo usam o padrão da plataforma, {fallback}, até que um administrador escolha um modelo ativado ou ative {model} de novo.",
  "agentEnvironment.modelDefaultRetiredNote":
    "{model} não está mais no catálogo da plataforma, então sessões e automações que não indicam um modelo usam o padrão da plataforma, {fallback}, até que um administrador escolha outro modelo.",
  "agentEnvironment.idleTimeoutTitle": "Tempo limite de inatividade",
  "agentEnvironment.idleTimeoutDescription":
    "Por quanto tempo o sandbox de uma sessão continua ativo depois que o turno termina ou o último editor se desconecta. Uma mensagem para uma sessão encerrada inicia um sandbox novo que continua a conversa. Os sandboxes de automações e de sessões iniciadas por outra sessão são encerrados assim que o turno termina.",
  "agentEnvironment.idleTimeoutLabel": "Minutos",
  "agentEnvironment.idleTimeoutSave": "Salvar tempo limite",
  "agentEnvironment.idleTimeoutHelp":
    "De {min} a {max} minutos. Workspaces sem valor próprio usam {min}.",
  "agentEnvironment.idleTimeoutInvalid":
    "Insira um número inteiro de minutos entre {min} e {max}.",
  "agentEnvironment.idleTimeoutEnterpriseOnly":
    "Somente workspaces Enterprise podem alterar o tempo limite de inatividade.",
  "agentEnvironment.idleTimeoutSaved":
    "Tempo limite de inatividade definido para {minutes} minutos",
  "agentEnvironment.idleTimeoutSaveFailed":
    "Não foi possível salvar o tempo limite de inatividade. Tente novamente.",
};

export default ptAgentEnvironment;
