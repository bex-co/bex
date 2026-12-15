import { vi } from "vitest";

export class Watch {
  static readonly CLOSED = 2;
  readyState = 1;
  onmessage?: () => void;
  onerror?: () => void;
  close = vi.fn(() => {
    this.readyState = Watch.CLOSED;
  });
  constructor(
    readonly url: string,
    readonly options: EventSourceInit,
  ) {}
}

export function stubWatches() {
  const watches: Watch[] = [];
  vi.stubGlobal(
    "EventSource",
    class extends Watch {
      constructor(url: string, options: EventSourceInit) {
        super(url, options);
        watches.push(this);
      }
    },
  );
  return watches;
}
