const deUsage: Record<string, string> = {
  "usage.pageTitle": "Abrechnung",
  "usage.pageSubtitle":
    "Zahlung, Rechnungen und der bisherige Monatsverbrauch des Workspace",
  "usage.sectionNavigation": "Abrechnungsbereiche",
  "usage.resourceCapsServices": "Services",
  "usage.resourceCapsPostgres": "Postgres",
  "usage.resourceCapsKeyValues": "Key Value",
  "usage.resourceCapsFree": "Free: {used} von {limit}",
  "usage.freeHoursTitle": "Monatlich enthaltene Nutzung",
  "usage.freeHoursDescription":
    "Free Web Services teilen sich pro Workspace ein monatliches Kontingent an Instanzstunden. Zeit im heruntergefahrenen Zustand zählt nicht.",
  "usage.freeHoursUsed":
    "{used} von {included} Free-Instanzstunden in diesem Monat verbraucht",
  "usage.freeHoursNear":
    "Du bist nah am Kontingent. Wenn es aufgebraucht ist, werden deine Free Web Services bis zum Beginn des nächsten Monats pausiert.",
  "usage.freeHoursSpent":
    "Das Kontingent ist aufgebraucht. Free Web Services sind bis zum Beginn des nächsten Monats pausiert; stelle einen Service auf einen kostenpflichtigen Tarif um, um ihn jetzt auszuführen.",
  "usage.buildMinutesTitle": "Pipeline-Minuten",
  "usage.buildMinutesDescription":
    "Builds und Pre-Deploy-Befehle verbrauchen Pipeline-Minuten. Dein Tarif enthält jeden Monat einige; darüber hinausgehende Minuten werden pro Minute abgerechnet.",
  "usage.buildMinutesUsed":
    "{used} von {included} enthaltenen Build-Minuten in diesem Monat verbraucht",
  "usage.buildMinutesNear":
    "Du bist nah an deinen enthaltenen Build-Minuten. Ohne Zahlungsmethode werden neue Builds und Pre-Deploy-Befehle gestoppt, wenn sie aufgebraucht sind, bis zum Beginn des nächsten Monats.",
  "usage.buildMinutesSpent":
    "Die enthaltenen Build-Minuten sind aufgebraucht. Weitere Minuten werden pro Minute abgerechnet; ohne Zahlungsmethode werden neue Builds und Pre-Deploy-Befehle bis zum Beginn des nächsten Monats gestoppt.",
  "usage.bandwidthTitle": "Ausgehende Bandbreite",
  "usage.bandwidthDescription":
    "Traffic, den deine Services ins Internet senden, und Downloads aus deinem Objektspeicher verbrauchen Bandbreite. Dein Tarif enthält jeden Monat einen Teil; darüber hinausgehende Bandbreite wird mit ${rate} pro GB abgerechnet.",
  "usage.bandwidthUsed":
    "{used} von {included} GB enthaltener Bandbreite in diesem Monat verbraucht",
  "usage.bandwidthNear":
    "Du bist nah an deiner enthaltenen Bandbreite. Ohne Zahlungsmethode werden die Services deines Workspace heruntergefahren, wenn sie aufgebraucht ist, bis zum Beginn des nächsten Monats.",
  "usage.bandwidthSpent":
    "Die enthaltene Bandbreite ist aufgebraucht. Weitere Bandbreite wird pro GB abgerechnet; ohne Zahlungsmethode werden die Services deines Workspace bis zum Beginn des nächsten Monats heruntergefahren.",
  "usage.customDomainsTitle": "Benutzerdefinierte Domains",
  "usage.customDomainsDescription":
    "Dein Plan enthält eine Anzahl verifizierter benutzerdefinierter Domains. Jede weitere Domain wird pro Monat berechnet, für die Zeit, in der sie verifiziert ist. Das Hinzufügen einer Domain wird nie wegen der Anzahl abgelehnt.",
  "usage.customDomainsUsed":
    "{used} von {included} enthaltenen benutzerdefinierten Domains in Verwendung",
  "usage.customDomainsNear":
    "Du näherst dich den in deinem Plan enthaltenen benutzerdefinierten Domains. Jede weitere Domain wird pro Monat berechnet.",
  "usage.customDomainsSpent":
    "Die in deinem Plan enthaltenen benutzerdefinierten Domains sind in Verwendung. Jede weitere verifizierte Domain wird pro Monat berechnet.",
  "usage.categoryCustomDomains": "Benutzerdefinierte Domains",
  "usage.categoryWorkspacePlan": "Workspace-Tarif",
  "usage.chargePlanFee": "Monatliche Gebühr",
  "usage.chargePlanFeeWaived":
    "Gebühr erlassen: keine Services, keine Aktivität",
  "usage.chargePlanFeeRate": "Nach Zeit im Tarif",
  "usage.planFeeStarts":
    "Die Tarifgebühr von {price} pro Monat wird ab dem {date} (UTC) berechnet. Bis dahin kostet der Tarif nichts, und du kannst ihn ändern.",
  "usage.planFeeCharged":
    "{price} pro Monat für die Zeit im Tarif, abgerechnet nach jedem Monat. Ein Monat ohne Services und ohne Aktivität wird nicht berechnet.",
  "usage.chargeCronMinimum": "Cron-Job-Mindestbetrag",
  "usage.chargeCronMinimumRate": "Mindestens ${minimum}/Monat",
  "usage.chargeCustomDomains":
    "Benutzerdefinierte Domains über den Plan hinaus",
  "usage.chargeIncluded": "{included} enthalten",
  "usage.pipelineTitle": "Build-Pipeline",
  "usage.pipelineDescription":
    "Builds und Pre-Deploy-Befehle verbrauchen Pipeline-Minuten. Minuten über die in deinem Tarif enthaltenen hinaus werden pro Minute abgerechnet, bis zum monatlichen Ausgabenlimit, das du festlegst. Wenn das Limit erreicht ist, werden Builds bis zum nächsten Monat gestoppt.",
  "usage.pipelineSpendLimitValue": "Ausgabenlimit: {limit} pro Monat",
  "usage.pipelineSpendLimitNone": "Kein Ausgabenlimit",
  "usage.pipelineSpendLimitSet": "Ausgabenlimit festlegen",
  "usage.pipelineSpendLimitEdit": "Bearbeiten",
  "usage.pipelineSpendLimitRemove": "Limit entfernen",
  "usage.pipelineSpendLimitDialogTitle": "Ausgabenlimit festlegen",
  "usage.pipelineSpendLimitDialogDescription":
    "Der Höchstbetrag, den dieser Workspace pro Monat für Build-Minuten über die im Tarif enthaltenen hinaus ausgibt. Wenn er erreicht ist, werden neue Builds und Pre-Deploy-Befehle bis zum Beginn des nächsten Monats gestoppt.",
  "usage.pipelineSpendLimitLabel": "Monatliches Limit (USD)",
  "usage.pipelineSpendLimitInvalid":
    "Geben Sie einen Betrag in US-Dollar mit höchstens zwei Nachkommastellen ein.",
  "usage.pipelineSpendLimitSave": "Speichern",
  "usage.pipelineSpendLimitSaved":
    "Ausgabenlimit auf {limit} pro Monat festgelegt",
  "usage.pipelineSpendLimitRemoved": "Ausgabenlimit entfernt",
  "usage.pipelineSpendLimitError":
    "Das Ausgabenlimit konnte nicht aktualisiert werden",
  "usage.pipelineSpendLimitUnreadable":
    "Das Ausgabenlimit konnte nicht geladen werden. Lade die Seite neu und versuche es erneut.",
  "usage.pipelineSpendLimitForbidden":
    "Nur Abrechnungsverantwortliche können das Ausgabenlimit sehen und ändern.",
  "usage.resourceCapsNearLimit": "Nahe am Limit",
  "usage.resourceCapsLimitReached": "Limit erreicht",
  "usage.resourceCapsFinishingDeletion": "{count} werden noch gelöscht",
  "usage.resourceCapsFinishingDeletionHint":
    "Zählt weiter zu deinem Limit, bis das Löschen abgeschlossen ist",
  "usage.billingDetailsDeniedTitle":
    "Abrechnungsdetails sind für deine Rolle nicht verfügbar",
  "usage.errorTitle": "Nutzung konnte nicht geladen werden",
  "usage.monthPickerLabel": "Monat auswählen",
  "usage.currentMonth": "Aktueller Monat",
  "usage.creditsTitle": "Verbleibendes Guthaben",
  "usage.creditsDescription":
    "Aktionsguthaben, das auf Rechnungen angerechnet wird, bevor deine Zahlungsmethode belastet wird",
  "usage.creditsExpiryNote": "{amount} davon verfallen am {date}",
  "usage.creditsCardStillRequired":
    "Auch mit Guthaben ist weiterhin eine Zahlungsmethode erforderlich: Das Guthaben deckt Rechnungen zuerst, und deine Karte zahlt einen etwaigen Rest.",
  "usage.colInvoicePeriod": "Zeitraum",
  "usage.colInvoiceStatus": "Status",
  "usage.colInvoiceAmount": "Betrag",
  "usage.colInvoiceActions": "Aktionen",
  "usage.billingSetupTitle": "Abrechnungseinrichtung",
  "usage.billingSetupDescription":
    "Zahlungseinzug und Steuerbereitschaft für diesen Workspace",
  "usage.billingTestMode": "Stripe-Testmodus",
  "usage.billingMode": "Stripe Billing",
  "usage.billingReady": "Bereit",
  "usage.billingActionNeeded": "Aktion erforderlich",
  "usage.billingCustomerStatus": "Kunde",
  "usage.billingSubscriptionStatus": "Nutzungsbasiertes Abonnement",
  "usage.billingPaymentStatus": "Zahlungsmethode",
  "usage.billingTaxStatus": "Automatische Steuer",
  "usage.billingLifecycleStatus": "Einzugsstatus",
  "usage.billingLifecycleGrace":
    "Zahlung fehlgeschlagen ({reason}). Der Workspace bleibt während der Kulanzfrist verfügbar; eine umkehrbare Sperrung ist nach {deadline} geplant.",
  "usage.billingLifecycleEnforced":
    "Die Abrechnungsdurchsetzung ist aktiv ({reason}). Compute ist pausiert, aber Datenbanken, Key-Value-Daten, Secrets und Abrechnungsnachweise wurden nicht gelöscht.",
  "usage.billingLifecycleRecovering":
    "Zahlung eingegangen. bex stellt nur die Ressourcen wieder her, die durch die Abrechnungsdurchsetzung geändert wurden.",
  "usage.billingLifecycleExcluded":
    "Dieser Workspace ist von einem Operator vom Stripe-Einzug ausgenommen.",
  "usage.billingLifecycleComped":
    "Dieser Workspace wird bewertet, ist aber von einem Operator vollständig kostenfrei gestellt.",
  "usage.billingLifecycleUnknown":
    "Der Abrechnungsstatus ist {reason}. Nutze das Abrechnungsportal oder {support}.",
  "usage.billingNoDeadline": "keine Frist gemeldet",
  "usage.billingOff": "Aus",
  "usage.billingAddPayment": "Zahlungsmethode hinzufügen",
  "usage.billingUpdatePayment": "Zahlungsmethode aktualisieren",
  "usage.billingAddPaymentTest": "Test-Zahlungsmethode hinzufügen",
  "usage.billingUpdatePaymentTest": "Test-Zahlungsmethode aktualisieren",
  "usage.billingOpenPortal": "Abrechnungsportal öffnen",
  "usage.billingHostedNote":
    "Zahlungsdaten werden nur auf von Stripe gehosteten Seiten eingegeben. bex sendet nie einen Stripe-Server-Schlüssel an deinen Browser.",
  "usage.billingUnavailable":
    "Die Abrechnungsdetails sind gerade nicht verfügbar. Versuch es später erneut.",
  "usage.billingCheckoutError":
    "Stripe Checkout konnte nicht geöffnet werden. Versuche es erneut.",
  "usage.billingPortalError":
    "Das Stripe-Abrechnungsportal konnte nicht geöffnet werden. Versuche es erneut.",
  "usage.paymentRequiredTitle":
    "Füge eine Zahlungsmethode hinzu, um fortzufahren",
  "usage.paymentRequiredDescription":
    "Diese Aktion benötigt eine Zahlungsmethode. Schließe Stripe Checkout im neuen Tab ab; die Aktion wird automatisch fortgesetzt, sobald alles bereit ist.",
  "usage.paymentRequiredRetrying":
    "Zahlungsmethode gefunden. Deine Aktion wird erneut versucht…",
  "usage.paymentRequiredCancel": "Abbrechen",
  "usage.planTitle": "Tarif",
  "usage.planChange": "Tarif ändern",
  "usage.paymentMethodTitle": "Zahlungsmethode",
  "usage.paymentMethodCard": "{brand} mit Endziffern {last4}",
  "usage.paymentMethodOnFile": "Zahlungsmethode hinterlegt",
  "usage.paymentMethodNone": "Keine Zahlungsmethode",
  "usage.paymentMethodRemove": "Karte entfernen",
  "usage.paymentMethodRemoveCharges":
    "Noch nicht abgerechnete Nutzung wird zuerst von dieser Karte abgebucht. Danach werden alle hinterlegten Zahlungsmethoden entfernt.",
  "usage.paymentMethodRemoveWait":
    "Ab dem {date} kannst du wieder eine Karte hinzufügen.",
  "usage.paymentMethodRemoveConfirm":
    "Mir ist bewusst, dass ich nach dem Entfernen meiner Karte meine kostenpflichtigen Dienste und Funktionen erst nach dem {date} wieder erstellen oder wiederherstellen kann",
  "usage.paymentMethodRemoveInUse":
    "Solange es in deinem Workspace einen aktiven, kostenpflichtigen Dienst gibt, brauchst du eine gültige Karte. Um deine Karte zu entfernen, musst du deine kostenpflichtigen Dienste herabstufen, pausieren oder löschen.",
  "usage.paymentMethodRemoveInUsePlan":
    "Um deine Karte zu entfernen, stelle diesen Workspace auf den Hobby-Plan um.",
  "usage.paymentMethodRemoveInUseStorage":
    "Ein Datenträger, eine Postgres-Datenbank und eine Key-Value-Instanz benötigen die Karte auch im pausierten Zustand: Lösche sie stattdessen.",
  "usage.paymentMethodRemoveError":
    "Die Karte konnte nicht entfernt werden. Versuche es erneut.",
  "usage.paymentMethodRemoved":
    "Karte entfernt. Ab dem {date} kannst du eine neue hinzufügen.",
  "usage.paymentMethodLocked":
    "Die Karte dieses Workspace wurde entfernt. Ab dem {date} kannst du eine Zahlungsmethode hinzufügen.",
  "usage.billedKind.service": "Dienst",
  "usage.billedKind.disk": "Datenträger",
  "usage.billedKind.postgres": "Postgres",
  "usage.billedKind.key_value": "Key Value",
  "usage.billedKind.custom_domains": "Benutzerdefinierte Domains",
  "usage.billedKind.workspace_plan": "Workspace-Plan",
  "usage.billedKind.sandbox": "Sandbox",
  "usage.billedKind.sandbox_snapshot": "Sandbox-Snapshot",
  "usage.billedKind.agent_session": "Agent-Sitzung",
  "usage.billingEmailTitle": "Rechnungs-E-Mail",
  "usage.billingEmailDescription":
    "Abrechnungshinweise für diesen Workspace gehen an diese Adresse, und seine Rechnungen sind an sie adressiert.",
  "usage.billingEmailHobbyNote":
    "Hobby-Workspaces verwenden die Konto-E-Mail des Inhabers. Eine eigene Rechnungs-E-Mail gibt es ab Pro.",
  "usage.billingEmailNone": "Keine Rechnungs-E-Mail",
  "usage.billingEmailUnreadable":
    "Die Rechnungs-E-Mail konnte nicht geladen werden.",
  "usage.billingEmailEdit": "Bearbeiten",
  "usage.billingEmailDialogTitle": "Rechnungs-E-Mail bearbeiten",
  "usage.billingEmailDialogDescription":
    "Abrechnungshinweise gehen außerdem an die Admins des Workspace unter ihren eigenen Adressen.",
  "usage.billingEmailLabel": "E-Mail-Adresse",
  "usage.billingEmailSave": "Speichern",
  "usage.billingEmailSaved": "Rechnungs-E-Mail auf {email} gesetzt",
  "usage.billingEmailError":
    "Die Rechnungs-E-Mail konnte nicht aktualisiert werden",
  "usage.billingInfoTitle": "Rechnungsangaben",
  "usage.billingInfoDescription":
    "Firmenname, Adresse und USt-IdNr. oder Steuernummer auf jeder Rechnung.",
  "usage.billingInfoBillTo": "Rechnung an",
  "usage.billingInfoCompanyName": "Firmenname",
  "usage.billingInfoAddress": "Adresse",
  "usage.billingInfoTaxId": "Steuernummer",
  "usage.billingInfoNotSet": "Nicht festgelegt",
  "usage.billingInfoUnreadable":
    "Die Rechnungsangaben konnten nicht geladen werden.",
  "usage.billingInfoCustomerNotReady":
    "Füge zuerst eine Zahlungsmethode hinzu; die Rechnungsangaben werden zusammen mit ihr gespeichert.",
  "usage.billingInfoAdd": "Rechnungsangaben hinzufügen",
  "usage.billingInfoEdit": "Bearbeiten",
  "usage.billingInfoDialogTitle": "Rechnungsangaben",
  "usage.billingInfoDialogDescription":
    "Zusätzliche Rechnungsangaben wie Firmenname, Adresse oder USt-IdNr., die ab jetzt auf allen Rechnungen stehen.",
  "usage.billingInfoCompanyNameHint":
    "Leer lassen, um auf den Namen des Workspace abzurechnen.",
  "usage.billingInfoCountry": "Land",
  "usage.billingInfoCountryPlaceholder": "Land auswählen",
  "usage.billingInfoNoCountry": "Kein Land",
  "usage.billingInfoCountryRequired": "Wähle ein Land aus",
  "usage.billingInfoLine1": "Adresszeile 1",
  "usage.billingInfoLine2": "Adresszeile 2",
  "usage.billingInfoCity": "Stadt",
  "usage.billingInfoState": "Bundesland / Provinz / Region",
  "usage.billingInfoPostalCode": "Postleitzahl",
  "usage.billingInfoTaxIdType": "Art der Steuernummer",
  "usage.billingInfoSave": "Speichern",
  "usage.billingInfoSaved":
    "Rechnungsangaben gespeichert. Neue Rechnungen gehen an {name}.",
  "usage.billingInfoError":
    "Die Rechnungsangaben konnten nicht gespeichert werden",
  "usage.includedUsageTitle": "Enthaltene Nutzung",
  "usage.includedUsageDescription":
    "Was der Tarif dieses Workspace enthält und wie viel davon genutzt wird.",
  "usage.chargesTitle": "Kosten",
  "usage.chargesDescriptionEstimate":
    "In diesem Zeitraum bisher angefallen, bewertet nach der bex-Preisliste. Eine Schätzung, keine Rechnung.",
  "usage.chargesDescriptionInvoiced":
    "In diesem Zeitraum bisher angefallen, wie von Stripe bewertet.",
  "usage.amountDueAfterCredits": "Fälliger Betrag nach Guthaben",
  "usage.chargesEmpty": "Keine Nutzung in diesem Zeitraum.",
  "usage.coveragePartial": "Teilweise Daten",
  "usage.coveragePartialLead":
    "Diese Schätzung zählt die Nutzung möglicherweise zu niedrig.",
  "usage.coveragePartialThrough": "Gemessen bis {through}.",
  "usage.coveragePartialSources": "Beeinträchtigte Messquellen: {sources}.",
  "usage.expandAll": "Alle ausklappen",
  "usage.collapseAll": "Alle einklappen",
  "usage.totalToDate": "Gesamt seit Monatsbeginn",
  "usage.totalForPeriod": "Gesamt für den Zeitraum",
  "usage.totalBillingPeriodWindow":
    "Gesamt in diesem Abrechnungszeitraum ({start} – {end})",
  "usage.totalBillingPeriod": "Gesamt in diesem Abrechnungszeitraum",
  "usage.breakdownMonthToDate": "Aufschlüsselung oben: {month} bisher",
  "usage.projectedTotal": "Prognostizierte Gesamtsumme für {month}",
  "usage.projectedTotalBillingPeriod":
    "Prognose für diesen Abrechnungszeitraum",
  "usage.chargeFree": "Enthalten",
  "usage.resourceDeleted": "(gelöscht)",
  "usage.categoryServices": "Services",
  "usage.categoryPostgres": "Postgres",
  "usage.categoryKeyValue": "Key Value",
  "usage.categoryObjectStorage": "Objektspeicher",
  "usage.categoryAgentSessions": "Agent-Sitzungen",
  "usage.chargeDisk": "Disk",
  "usage.chargeAgentModelCost": "Modellnutzung",
  "usage.chargeAgentModelRate": "Anbieterkosten + 30 %",
  "usage.chargeAgentModelInputTokens": "Input-Tokens",
  "usage.chargeAgentModelOutputTokens": "Output-Tokens",
  "usage.chargeAgentModelCacheReadTokens": "Cache-Lese-Tokens",
  "usage.chargeAgentModelCacheWriteTokens": "Cache-Schreib-Tokens",
  "usage.categorySandboxes": "Sandboxes",
  "usage.chargeCompute": "Compute",
  "usage.chargeCronCompute": "Cron-Job-Compute",
  "usage.chargeBandwidth": "Bandbreite",
  "usage.chargeBuild": "Build-Minuten",
  "usage.chargeStorage": "Speicher",
  "usage.chargeStorageUsed": "Belegter Speicher",
  "usage.chargeStorageCapacityUnbilled": "Speicher (noch nicht abgerechnet)",
  "usage.chargeSandboxCompute": "Sandbox-Compute",
  "usage.chargeSandboxMemory": "Sandbox-Arbeitsspeicher",
  "usage.chargeSandboxMemoryUnbilled":
    "Sandbox-Arbeitsspeicher (in Compute enthalten)",
  "usage.chargeSandboxCpu": "Sandbox-CPU",
  "usage.chargeSandboxCpuUnbilled": "Sandbox-CPU (in Compute enthalten)",
  "usage.sandboxUsageBilledFromNote":
    "Seit {date} UTC wird eine laufende Sandbox nach genutzter CPU und zugewiesenem Arbeitsspeicher abgerechnet. Frühere Sandbox-Nutzung wurde als Sandbox-Compute abgerechnet.",
  "usage.agentSandboxUsageBilledFromNote":
    "Die Sandbox einer Agent-Sitzung wird ab {date} UTC so abgerechnet; davor wird ihre Nutzung als Sandbox-Compute abgerechnet.",
  "usage.storageCapacityBilledFromNote":
    "Ab {date} UTC wird eine Postgres-Datenbank wie bei Render nach ihrer Speicherkapazität abgerechnet, und ihr belegter Speicher wird mit $0 angezeigt; der Speicher eines Key Value wird nicht berechnet. Davor wurde bei beiden der belegte Speicher abgerechnet.",
  "usage.chargeSandboxSnapshotStorage": "Sandbox-Snapshot-Speicher",
  "usage.chargeObjectStorage": "Speicher",
  "usage.chargeObjectStorageIngress": "Eingehende Bandbreite",
  "usage.chargeObjectStorageEgress": "Ausgehende Bandbreite",
  "usage.creditsTotalLabel": "Gesamtguthaben",
  "usage.invoiceHistoryTitle": "Rechnungsverlauf",
  "usage.invoiceHistoryDescription": "Deine abgeschlossenen Rechnungen.",
  "usage.invoiceKindAgentModelCharge": "Agent-Modellkosten",
  "usage.invoiceActionsMenu": "Aktionen für die Rechnung {period}",
  "usage.invoicePayNow": "Jetzt bezahlen",
  "usage.invoiceDownloadPdf": "PDF herunterladen",
  "usage.invoiceStatusOpen": "Unbezahlt",
  "usage.invoiceStatusPaid": "Bezahlt",
  "usage.invoiceStatusVoid": "Storniert",
  "usage.invoiceStatusUncollectible": "Uneinbringlich",
  "usage.invoiceHistoryChargesNote":
    "Im Laufe eines Monats angefallene Agent-Modellkosten werden von der Rechnung dieses Monats abgezogen.",
  "usage.creditsAppliedLine":
    "Angerechnetes Guthaben −{applied} → fälliger Betrag {due}",
  "usage.chargesDescriptionPending":
    "In diesem Zeitraum bisher angefallen, bewertet nach der bex-Preisliste.",
  "usage.paymentMethodRejectedPrepaid":
    "Prepaid-Karten werden nicht akzeptiert; füge eine Kredit- oder Debitkarte hinzu.",
  "usage.paymentMethodRejectedUnpaidBalance":
    "Diese Karte ist mit einem offenen Saldo verknüpft; füge eine andere Karte hinzu.",
  "usage.paymentMethodRejectedPrepaidKept":
    "Die zuletzt hinzugefügte Karte wurde nicht akzeptiert, weil sie eine Prepaid-Karte ist. Die hinterlegte Zahlungsmethode ist unverändert.",
  "usage.paymentMethodRejectedUnpaidBalanceKept":
    "Die zuletzt hinzugefügte Karte wurde nicht akzeptiert, weil sie mit einem offenen Saldo verknüpft ist. Die hinterlegte Zahlungsmethode ist unverändert.",
  "usage.agentModelTitle": "Agent-Modell",
  "usage.agentModelPricing":
    "Abgerechnet zu den Kosten des Modellanbieters + 30 %.",
  "usage.agentModelStopped":
    "Ein gestoppter Turn wird für das bereits Generierte berechnet.",
  "usage.agentModelEstimated_one":
    "Enthält {amount}, geschätzt für {count} gestoppte Anfrage",
  "usage.agentModelEstimated_other":
    "Enthält {amount}, geschätzt für {count} gestoppte Anfragen",
  "usage.agentModelMonthToDate": "Seit Monatsbeginn",
  "usage.agentModelPeriodTotal": "Gesamt für den Monat",
  "usage.agentModelBreakdown_one":
    "Aufschlüsselung nach Modell ({count} Modell)",
  "usage.agentModelBreakdown_other":
    "Aufschlüsselung nach Modell ({count} Modelle)",
  "usage.agentModelEmpty": "Keine Agent-Modellnutzung in diesem Zeitraum.",
  "usage.lessThanAmount": "<{amount}",
  "usage.pipelineMinutesExceeded":
    "Du hast die maximale Anzahl an {minutes} aufgebraucht, die dein Ausgabenlimit festlegt. {learnMore}.",
  "usage.pipelineMinutesLink": "Pipeline-Minuten",
  "usage.pipelineMinutesLearnMore": "Mehr erfahren",
  "usage.invoicePageTitle": "Rechnung",
  "usage.usagePageTitle": "Nutzung",
  "usage.pendingInvoicePageTitle": "Ausstehende Rechnung",
  "usage.invoiceForPeriodTitle": "Rechnung für {period}",
  "usage.usageForPeriodTitle": "Nutzung für {period}",
  "usage.invoiceDownloadButton": "Herunterladen",
  "usage.invoiceDownloadCsv": "Als CSV herunterladen",
  "usage.invoiceDownloadPdfMenu": "Als PDF herunterladen",
  "usage.unpaidInvoiceBannerTitle": "Unbezahlte Rechnung",
  "usage.unpaidInvoiceBannerBody":
    "Deine Rechnung für {period} ist überfällig.",
  "usage.unpaidInvoicePayAction": "Rechnung bezahlen",
  "usage.noInvoiceForPeriod": "Keine Rechnung für {period}.",
  "usage.noUsageForPeriod": "Keine Nutzung für {period}.",
  "usage.invoiceHistoryAction": "Rechnungsverlauf",
  "usage.pendingInvoiceEntity": "ausstehende Rechnung",
  "usage.invoiceSubtotal": "Zwischensumme",
  "usage.invoiceCreditsApplied": "Angewendete Guthaben",
  "usage.invoiceTotal": "Gesamt",
  "usage.invoiceBreakdownMonthTotal": "Gemessene Aufschlüsselung ({period})",
  "usage.invoiceSummaryDescription":
    "Abgeschlossene Rechnung vom {start} bis {end}.",
  "usage.invoiceSummaryDescriptionNoRange":
    "Übersicht der abgeschlossenen Rechnung.",
};

export default deUsage;
