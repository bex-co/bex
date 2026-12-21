import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";

export type CommitFieldsFragment = { __typename: 'GitCommit', id: string, message: string, shortId: string, url: string };

export const CommitFieldsFragmentDoc = {"kind":"Document","definitions":[{"kind":"FragmentDefinition","name":{"kind":"Name","value":"CommitFields"},"typeCondition":{"kind":"NamedType","name":{"kind":"Name","value":"GitCommit"}},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"message"}},{"kind":"Field","name":{"kind":"Name","value":"shortId"}},{"kind":"Field","name":{"kind":"Name","value":"url"}}]}}]} as unknown as DocumentNode<CommitFieldsFragment, unknown>;