import type { TranslationEntry } from "@/i18n";

const es: Record<string, TranslationEntry> = {
  "connectedAgents.title": {
    message: "Agentes conectados",
    description: "Connected Agents settings card title",
  },
  "connectedAgents.description": {
    message:
      "Clientes OAuth que has autorizado para actuar en tu nombre. Al revocar uno, sus tokens de acceso dejan de ser válidos de inmediato. Es posible que las autorizaciones del 24 de diciembre de 2026 o anteriores no aparezcan aquí; “Desconectar todo” también las anula.",
    description:
      "Connected Agents settings card description. Hydra does not list some approvals from that date or earlier; Disconnect all is connectedAgents.disconnectAll",
  },
  "connectedAgents.colClient": {
    message: "Cliente",
    description: "Connected Agents table column: client name",
  },
  "connectedAgents.colScopes": {
    message: "Scopes",
    description: "Connected Agents table column: granted scopes",
  },
  "connectedAgents.colGranted": {
    message: "Concedido",
    description: "Connected Agents table column: grant date",
  },
  "connectedAgents.emptyTitle": {
    message: "No hay agentes en la lista",
    description:
      "Connected Agents empty state title: the list is empty, which does not mean nothing has access",
  },
  "connectedAgents.emptyBody": {
    message: "Los agentes y las apps que autorices aparecen aquí.",
    description: "Connected Agents empty state body",
  },
  "connectedAgents.errorTitle": {
    message: "No se pudieron cargar los agentes conectados",
    description: "Connected Agents generic error state title",
  },
  "connectedAgents.errorBody": {
    message: "Algo salió mal. Inténtalo de nuevo en un momento.",
    description: "Connected Agents generic error state body",
  },
  "connectedAgents.revoke": {
    message: "Revocar",
    description: "Connected Agents row revoke confirmation button",
  },
  "connectedAgents.revokeNamed": {
    message: "Revocar el agente conectado {name}",
    description:
      "Connected Agents row revoke button aria-label identifying the client",
  },
  "connectedAgents.revokeConfirmTitle": {
    message: "¿Revocar el acceso de “{name}”?",
    description: "Connected Agents revoke confirmation dialog title",
  },
  "connectedAgents.revokeConfirmBody": {
    message:
      "Esto invalida de inmediato todos los tokens de acceso de este cliente. Tendrá que volver a autorizarse para actuar en tu nombre.",
    description: "Connected Agents revoke confirmation dialog body",
  },
  "connectedAgents.revokeCancel": {
    message: "Cancelar",
    description: "Connected Agents revoke confirmation dialog cancel button",
  },
  "connectedAgents.revokeSuccess": {
    message: "Acceso de “{name}” revocado",
    description: "Connected Agents revoke success toast",
  },
  "connectedAgents.revokeError": {
    message: "No se pudo revocar el acceso de “{name}”",
    description: "Connected Agents revoke failure toast",
  },
  "connectedAgents.disconnectAll": {
    message: "Desconectar todo",
    description:
      "Connected Agents button, and its confirmation button, that ends every OAuth client's access at once",
  },
  "connectedAgents.disconnectAllConfirmTitle": {
    message: "¿Desconectar todos los agentes y las apps?",
    description: "Connected Agents disconnect-all confirmation dialog title",
  },
  "connectedAgents.disconnectAllConfirmBody": {
    message:
      "Todos los agentes y las apps que has autorizado pierden de inmediato el acceso a tu cuenta, incluidos los que no aparecen aquí. También se cierra tu sesión en la CLI de bex y en las apps de escritorio y móvil de bex en todos los dispositivos. Tus claves de API y las sesiones del navegador siguen funcionando.",
    description: "Connected Agents disconnect-all confirmation dialog body",
  },
  "connectedAgents.disconnectAllSuccess": {
    message: "Se desconectaron todos los agentes y las apps",
    description: "Connected Agents disconnect-all success toast",
  },
  "connectedAgents.disconnectAllError": {
    message: "No se pudo desconectar todo. Inténtalo de nuevo.",
    description: "Connected Agents disconnect-all failure toast",
  },
};

export default es;
