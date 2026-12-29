/** A value as one RFC 4180 CSV field: quoted only when it has to be. */
export function quoteCsvField(value: string): string {
  return /[",\n\r]/.test(value) ? `"${value.replaceAll('"', '""')}"` : value;
}

/** A spreadsheet treats a cell starting with one of these as a formula. */
const FORMULA_LEAD = /^[=+\-@\t\r\n]/;

/**
 * quoteCsvField for text a tenant wrote: a value a spreadsheet would read as a
 * formula gets a leading `'`, so it stays text. A column of numbers uses
 * quoteCsvField instead, since the prefix would turn an amount into text.
 */
export function csvTextField(value: string): string {
  return quoteCsvField(FORMULA_LEAD.test(value) ? `'${value}` : value);
}
