// A letter's average width, in font sizes. The widest long words in the app's
// labels, which are Russian, come to 0.6.
const LETTER_WIDTH = 0.62;
// A line can break after a hyphen, but not between one and a digit. Chinese,
// Japanese and Korean break anywhere, and so may an email address: whole on one
// line, a long one would stay small.
const BREAKS = /\S+@\S+|[^\w.À-ӿ-]+|-(?!\d)/;

/** The largest text scale at which every word of `text` fits on a line. */
export function wordScale(
  text: string,
  fontSize: number,
  lineWidth: number,
): number {
  const longest = Math.max(1, ...text.split(BREAKS).map((word) => word.length));
  return Math.max(1, lineWidth / (longest * fontSize * LETTER_WIDTH));
}
