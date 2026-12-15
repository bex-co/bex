import type { ApolloClient } from "@apollo/client";
import { screen } from "@testing-library/react";
import { expect } from "vitest";
import { DefaultDataCenterDocument } from "@/graphql/definitions";

/** bex's one data center as bex-api answers it (ADR128). */
export const FSN1_WIRE = {
  __typename: "DataCenter" as const,
  id: "fsn1",
  name: "Falkenstein, Germany",
};

/**
 * Puts bex-api's `DefaultDataCenter` answer in `client`'s cache, where a
 * create page's Data center row reads it (w10/m1021). Returns a function that
 * takes it out again, for a client the file's other tests share.
 */
export function answerDefaultDataCenter(
  client: ApolloClient,
  dataCenter: {
    __typename: "DataCenter";
    id: string;
    name: string;
  } = FSN1_WIRE,
): () => void {
  client.writeQuery({
    query: DefaultDataCenterDocument,
    data: { defaultDataCenter: dataCenter },
  });
  return () => {
    client.cache.evict({ fieldName: "defaultDataCenter" });
    client.cache.gc();
  };
}

/**
 * A create page states where the new resource will run, in a row labelled
 * Data center, and offers no region: no control and no row is named Region
 * (w10/m1021, ADR128). New Postgres's "Datadog Region", Render's Datadog
 * site (w6/m1098), names where metrics go, not where the database runs.
 */
export async function expectDataCenterRowAndNoRegion(
  shown = "Falkenstein, Germany",
) {
  const value = await screen.findByTestId("create-data-center");
  expect(value).toHaveTextContent(shown);
  expect(value.closest(".grid")?.firstElementChild).toHaveTextContent(
    /^Data center/,
  );
  expect(screen.queryByLabelText(/^region$/i)).toBeNull();
  expect(screen.queryByRole("combobox", { name: /^region$/i })).toBeNull();
  expect(screen.queryByText(/^Region$/)).toBeNull();
}
