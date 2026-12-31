const ptAudit: Record<string, string> = {
  "audit.title": "Log de auditoria",
  "audit.description":
    "Quem fez o quê neste workspace, permitido ou negado — do mais recente para o mais antigo. Visível apenas para administradores do workspace.",
  "audit.columnTimestamp": "Data e hora",
  "audit.columnActor": "Autor",
  "audit.columnSource": "Origem",
  "audit.columnAction": "Ação",
  "audit.columnStatus": "Status",
  "audit.columnResource": "Recurso",
  "audit.changeRename": "Nome {from} → {to}",
  "audit.changeDomain": "Domínio {domain}",
  "audit.changeEnvGroup": "Grupo de ambiente {name}",
  "audit.changeEnvVars": "Variáveis {keys}",
  "audit.changeSecretFiles": "Arquivos secretos {names}",
  "audit.changeGrantScopes": "Escopos {scopes}",
  "audit.changeInstance": "Instância {instance}",
  "audit.statusAllowed": "Permitida",
  "audit.statusDenied": "Negada",
  "audit.actorUnknown": "Desconhecido",
  "audit.actorOutsider": "Não é membro",
  "audit.oauthDelegation": "{client} · {scopes}",
  "audit.loadMore": "Carregar mais",
  "audit.emptyTitle": "Nenhum evento de auditoria ainda",
  "audit.emptyBody": "As ações de gravação neste workspace aparecerão aqui.",
  "audit.errorTitle": "Não foi possível carregar o log de auditoria",
  "audit.errorBody":
    "Algo deu errado ao carregar a trilha de auditoria deste workspace. Tente novamente.",
  "audit.unavailableTitle": "Log de auditoria não configurado",
  "audit.unavailableBody":
    "Esta instalação do bex não tem um armazenamento de log de auditoria configurado.",
  "audit.planTitle": "Os logs de auditoria exigem o plano Pro",
  "audit.planBody":
    "Os logs de auditoria estão disponíveis no plano Pro e superiores. Este workspace está no plano Hobby.",
  "audit.exportStart": "Data de início (UTC)",
  "audit.exportEnd": "Data de término (UTC)",
  "audit.exportCSV": "Exportar como CSV",
  "audit.exportHint":
    "Exporta até {days} dias de eventos: data e hora, autor, evento, status e metadados.",
  "audit.exportRangeOrder":
    "A data de término deve ser igual ou posterior à data de início.",
  "audit.exportRangeTooLong":
    "Uma exportação pode abranger no máximo {days} dias.",
  "audit.exportTooLarge":
    "Este intervalo tem eventos demais para exportar de uma vez. Escolha um intervalo menor.",
  "audit.exportFailed": "A exportação falhou. Tente novamente.",
  "audit.exportRangeMissing": "Escolha uma data de início e uma de término.",
};

export default ptAudit;
