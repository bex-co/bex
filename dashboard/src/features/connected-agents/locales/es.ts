const es: Record<string, string> = {
  "connectedAgents.title": "Agentes conectados",
  "connectedAgents.description":
    "Clientes OAuth que has autorizado para actuar en tu nombre. Al revocar uno, sus tokens de acceso dejan de ser válidos de inmediato. Es posible que las autorizaciones del 24 de diciembre de 2026 o anteriores no aparezcan aquí; “Desconectar todo” también las anula.",
  "connectedAgents.colClient": "Cliente",
  "connectedAgents.colScopes": "Scopes",
  "connectedAgents.colGranted": "Concedido",
  "connectedAgents.emptyTitle": "No hay agentes en la lista",
  "connectedAgents.emptyBody":
    "Los agentes y las apps que autorices aparecen aquí.",
  "connectedAgents.errorTitle": "No se pudieron cargar los agentes conectados",
  "connectedAgents.errorBody":
    "Algo salió mal. Inténtalo de nuevo en un momento.",
  "connectedAgents.revoke": "Revocar",
  "connectedAgents.revokeNamed": "Revocar el agente conectado {name}",
  "connectedAgents.revokeConfirmTitle": "¿Revocar el acceso de “{name}”?",
  "connectedAgents.revokeConfirmBody":
    "Esto invalida de inmediato todos los tokens de acceso de este cliente. Tendrá que volver a autorizarse para actuar en tu nombre.",
  "connectedAgents.revokeCancel": "Cancelar",
  "connectedAgents.revokeSuccess": "Acceso de “{name}” revocado",
  "connectedAgents.revokeError": "No se pudo revocar el acceso de “{name}”",
  "connectedAgents.disconnectAll": "Desconectar todo",
  "connectedAgents.disconnectAllConfirmTitle":
    "¿Desconectar todos los agentes y las apps?",
  "connectedAgents.disconnectAllConfirmBody":
    "Todos los agentes y las apps que has autorizado pierden de inmediato el acceso a tu cuenta, incluidos los que no aparecen aquí. También se cierra tu sesión en la CLI de bex y en las apps de escritorio y móvil de bex en todos los dispositivos. Tus claves de API y las sesiones del navegador siguen funcionando.",
  "connectedAgents.disconnectAllSuccess":
    "Se desconectaron todos los agentes y las apps",
  "connectedAgents.disconnectAllError":
    "No se pudo desconectar todo. Inténtalo de nuevo.",
};

export default es;
