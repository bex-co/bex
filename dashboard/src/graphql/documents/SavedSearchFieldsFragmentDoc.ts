import type * as Types from "../schema-types";
import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";

export type SavedSearchFieldsFragment = { __typename: 'SavedSearch', id: string, name: string, type: Types.SavedSearchType, filters: Record<string, unknown> };

export const SavedSearchFieldsFragmentDoc = {"kind":"Document","definitions":[{"kind":"FragmentDefinition","name":{"kind":"Name","value":"SavedSearchFields"},"typeCondition":{"kind":"NamedType","name":{"kind":"Name","value":"SavedSearch"}},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"name"}},{"kind":"Field","name":{"kind":"Name","value":"type"}},{"kind":"Field","name":{"kind":"Name","value":"filters"}}]}}]} as unknown as DocumentNode<SavedSearchFieldsFragment, unknown>;