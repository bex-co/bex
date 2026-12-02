import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

export interface FakePi {
  api: ExtensionAPI;
  /** `ExtensionAPI` members the subject touched, in order. */
  touched: string[];
}

/**
 * A strict stand-in for Pi's `ExtensionAPI`, after Render's: reading any member throws, naming
 * it. The extension only hands pi to the MCP adapter, so a run that touches nothing proves it
 * registers nothing of its own. A member it starts to use has to be modelled here, with an
 * assertion about how it behaves.
 */
export function createFakePi(): FakePi {
  const touched: string[] = [];
  const api = new Proxy(
    {},
    {
      get(target, prop, receiver) {
        // Test runners and `await` probe these; answering honestly avoids spurious failures.
        if (typeof prop !== "string" || prop === "then" || prop === "constructor") {
          return Reflect.get(target, prop, receiver);
        }
        touched.push(prop);
        throw new Error(`ExtensionAPI: touched unmodelled member \`${prop}\``);
      },
    },
  ) as ExtensionAPI;
  return { api, touched };
}
