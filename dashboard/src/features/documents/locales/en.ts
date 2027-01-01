import type { TranslationEntry } from "@/i18n";

const enDocuments: Record<string, TranslationEntry> = {
  "documents.pageTitle": {
    message: "Compliance and Documents",
    description:
      "Title of the page that lists the documents bex offers, as Render names its page",
  },
  "documents.intro": {
    message: "Documents that bex gives every workspace, on every plan.",
    description: "One line under the Compliance and Documents title",
  },
  "documents.sectionTitle": {
    message: "Documents",
    description: "Title of the card that lists the documents",
  },
  "documents.view": {
    message: "View document",
    description: "Button that opens a document's file in a new tab",
  },
  "documents.viewNamed": {
    message: "View document: {name}",
    description:
      "The View document button for a screen reader, with the document's name",
  },
  "documents.openError": {
    message: "We weren’t able to load this document. Try again?",
    description:
      "Toast after the View document button failed; the button stays usable",
  },
  "documents.loadErrorTitle": {
    message: "We weren’t able to load your documents",
    description:
      "Heading shown in place of the documents when the list could not be read",
  },
  "documents.emptyTitle": {
    message: "No documents",
    description: "Heading shown when bex offers no document",
  },
  "documents.emptyBody": {
    message: "There are no documents here.",
    description: "Text under 'No documents'. It promises none.",
  },
  "documents.gdprDpaName": {
    message: "GDPR Data Processing Agreement",
    description:
      "Name of bex's data processing agreement under the EU General Data Protection Regulation (GDPR)",
  },
  "documents.gdprDpaDescription": {
    message:
      "The terms on which bex processes personal data for you. The agreement is in English.",
    description:
      "What the data processing agreement is, and that its text is in English only",
  },
};

export default enDocuments;
