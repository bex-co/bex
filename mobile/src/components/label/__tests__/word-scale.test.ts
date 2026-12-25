import { wordScale } from "../word-scale";

// The width of long words in the iPhone's font at large sizes, in font sizes.
const MEASURED: [string, number][] = [
  ["Datenbankbeobachtungen", 12.14],
  ["Fehlgeschlagen", 7.03],
  ["Datenbankgröße", 7.16],
  ["Arbeitsspeicher", 7.03],
  ["Comprobando", 6.38],
  ["Armazenamento", 7.31],
  ["Переменные", 6.07],
  ["Подключённые", 7.24],
];

describe("wordScale", () => {
  it("keeps the longest word of a text on one line", () => {
    for (const [word, width] of MEASURED) {
      const filled = (width * 16 * wordScale(`${word} im Test`, 16, 326)) / 326;
      expect(filled <= 1).toBe(true);
      // And no smaller than it has to be.
      expect(filled > 0.7).toBe(true);
    }
  });

  it("counts from one place a line can break to the next", () => {
    const eight = wordScale("Snapshot", 16, 326);
    expect(wordScale("Metrik-Snapshot", 16, 326)).toBe(eight);
    expect(wordScale("a b c Snapshot", 16, 326)).toBe(eight);
    // No break between a hyphen and a digit.
    expect(wordScale("qa-20261", 16, 326)).toBe(eight);
    // Chinese breaks after any character.
    expect(wordScale("数据库连接状态正常", 16, 326)).toBe(
      wordScale("a", 16, 326),
    );
  });

  it("lets an email address break anywhere, and keeps the words beside it whole", () => {
    const scale = wordScale("Snapshot", 16, 326);
    const address = "wilhelmina.worthington-featherstonehaugh@example.com";
    expect(wordScale(`Snapshot ${address}`, 16, 326)).toBe(scale);
    expect(wordScale(address, 16, 326)).toBe(wordScale("a", 16, 326));
  });

  it("never makes a text smaller than its own size", () => {
    expect(wordScale("averyveryverylongservicename", 18, 150)).toBe(1);
  });
});
