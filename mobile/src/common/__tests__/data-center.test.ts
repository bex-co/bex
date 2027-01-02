import { translator } from "../../translations/__tests__/translator";
import { dataCenterName } from "../data-center";

describe("dataCenterName", () => {
  const fsn1 = { id: "fsn1", name: "Falkenstein, Germany" };

  it("names a data center it knows in the chosen language", () => {
    expect(dataCenterName(translator("en"), fsn1)).toBe("Falkenstein, Germany");
    expect(dataCenterName(translator("de"), fsn1)).toBe(
      "Falkenstein, Deutschland",
    );
  });

  it("shows the server's name of one it does not know", () => {
    // "constructor" is a key that every object inherits.
    for (const id of ["ash", "constructor"])
      expect(
        dataCenterName(translator("de"), { id, name: "Ashburn, Virginia" }),
      ).toBe("Ashburn, Virginia");
  });

  it("names nothing before the server has answered", () => {
    expect(dataCenterName(translator("en"), undefined)).toBe(undefined);
  });
});
