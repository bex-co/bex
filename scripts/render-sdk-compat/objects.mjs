// Walk object storage with the unmodified Render TypeScript SDK (w22/074).
// The client is render.experimental.storage.objects, the one @renderinc/sdk's
// README documents for object storage, over Contract A's four routes (ADR112
// D2). The steps are objects.py's: in each region it puts a 0 B, a 1 B and a
// 5 MiB object under sdk-compat/ts-<run>/ (the 5 MiB one as a Readable with
// its size), lists them two to a page, gets each back comparing sha256, size
// and content type, checks the ETag is the MD5 of the bytes, deletes them and
// gets a deleted key, which must throw ClientError 404. Whatever failed, every
// key the run put is then deleted, and a last list checks none is left.
// Prints `PASS <step>` / `FAIL <step>: <error>`; exits with the failure count.
// Reads RENDER_API_KEY, RENDER_WORKSPACE_ID and BEX_API_URL (bare origin).
import { createHash, randomBytes } from "node:crypto";
import { Readable } from "node:stream";
import { ClientError, Render } from "@renderinc/sdk";

const regions = ["frankfurt", "oregon"];
const MiB = 1024 * 1024;
const objectsToPut = [
  { label: "0 B", size: 0 },
  { label: "1 B", size: 1, contentType: "text/plain" },
  { label: "5 MiB", size: 5 * MiB, contentType: "application/octet-stream", stream: true },
];
// Two to a page, so the run's three keys take at least two pages.
const page = 2;
// The fixture workspace holds few objects; a listing longer than this is a
// cursor that does not advance.
const maxPages = 500;

const objects = new Render({ baseUrl: process.env.BEX_API_URL }).experimental.storage.objects;
const ownerId = process.env.RENDER_WORKSPACE_ID;
const prefix = `sdk-compat/ts-${randomBytes(3).toString("hex")}/`;
// A key names its region, so the key alone tells the puts apart.
const attempted = new Set(); // every key a put was tried for, for cleanup
const stored = new Map(); // key -> the bytes of each put that returned
let failures = 0;

const digest = (algorithm, data) => createHash(algorithm).update(data).digest("hex");
const keyOf = (region, label) => `${prefix}${region}/${label.replace(" ", "")}.bin`;
const inRegion = (region, keys) => [...keys].filter((key) => key.startsWith(`${prefix}${region}/`)).sort();

function assert(ok, message) {
  if (!ok) throw new Error(message);
}

async function step(name, fn) {
  try {
    const detail = await fn();
    console.log(`PASS ${name}${detail ? ` (${detail})` : ""}`);
  } catch (err) {
    failures++;
    console.log(`FAIL ${name}: ${err?.name ?? "Error"}: ${err?.message ?? err}`);
  }
}

// Every object of the region, page by page: a Map of key to size, and the pages read.
async function listing(region, limit) {
  const found = new Map();
  let cursor;
  for (let pages = 1; ; pages++) {
    const res = await objects.list({ ownerId, region, cursor, limit });
    assert(res.objects.length <= limit, `${res.objects.length} objects on a page of ${limit}`);
    for (const obj of res.objects) found.set(obj.key, obj.size);
    if (!res.hasNext) return { found, pages };
    assert(res.nextCursor, "hasNext without a nextCursor");
    assert(pages < maxPages, `still hasNext after ${pages} pages`);
    cursor = res.nextCursor;
  }
}

async function putOne(region, { label, size, contentType, stream }) {
  const data = randomBytes(size);
  const key = keyOf(region, label);
  // Cleanup deletes the key whatever the call did.
  attempted.add(key);
  const result = await objects.put({ ownerId, region, key, data: stream ? Readable.from([data]) : data, size, contentType });
  stored.set(key, data);
  const etag = (result.etag ?? "").replaceAll('"', "");
  assert(etag === digest("md5", data), `ETag ${JSON.stringify(result.etag)} is not the MD5 of the bytes`);
  return `sha256 ${digest("sha256", data).slice(0, 12)}, ETag the MD5`;
}

async function getOne(region, { label, contentType }) {
  const key = keyOf(region, label);
  const want = stored.get(key);
  assert(want, "its put failed");
  const got = await objects.get({ ownerId, region, key });
  assert(got.size === want.length, `size ${got.size}, want ${want.length}`);
  const [have, need] = [digest("sha256", got.data), digest("sha256", want)];
  assert(have === need, `sha256 ${have.slice(0, 12)}, want ${need.slice(0, 12)}`);
  if (contentType) assert(got.contentType === contentType, `content type ${got.contentType}, want ${contentType}`);
  return `${got.size} bytes, sha256 matches${contentType ? `, ${got.contentType}` : ""}`;
}

async function cleanup(region) {
  for (const key of inRegion(region, attempted)) {
    await objects.delete({ ownerId, region, key }).catch((err) => {
      // A 404 is a put that stored nothing.
      if (!(err instanceof ClientError && err.statusCode === 404)) console.error(`cleanup: ${key}: ${err.message}`);
    });
    attempted.delete(key);
    stored.delete(key);
  }
  await step(`list ${region}: no key of the run is left`, async () => {
    const { found } = await listing(region, 100);
    const mine = [...found.keys()].filter((key) => key.startsWith(prefix));
    assert(mine.length === 0, `left ${mine.join(", ")}`);
    return `${found.size} objects in the region, none of the run's`;
  });
}

for (const region of regions) {
  try {
    for (const obj of objectsToPut) {
      await step(`put ${region} ${obj.label}${obj.stream ? " (stream)" : ""}`, () => putOne(region, obj));
    }
    await step(`list ${region}`, async () => {
      const { found, pages } = await listing(region, page);
      const mine = inRegion(region, found.keys()).map((key) => `${key}=${found.get(key)}`);
      const want = inRegion(region, stored.keys()).map((key) => `${key}=${stored.get(key).length}`);
      assert(mine.join() === want.join(), `listed [${mine.join(", ")}], want [${want.join(", ")}]`);
      assert(pages >= 2 || found.size <= page, `${found.size} objects on ${pages} page(s) of ${page}`);
      return `${want.length} keys of the run with their sizes, ${pages} pages of ${page}`;
    });
    for (const obj of objectsToPut) await step(`get ${region} ${obj.label}`, () => getOne(region, obj));
    for (const { label } of objectsToPut) {
      await step(`delete ${region} ${label}`, async () => {
        const key = keyOf(region, label);
        await objects.delete({ ownerId, region, key });
        attempted.delete(key);
        stored.delete(key);
      });
    }
    await step(`get ${region} a deleted key`, async () => {
      try {
        await objects.get({ ownerId, region, key: keyOf(region, "1 B") });
      } catch (err) {
        if (!(err instanceof ClientError)) throw err;
        assert(err.statusCode === 404, `ClientError ${err.statusCode}: ${err.message}`);
        return `ClientError 404: ${err.message}`;
      }
      throw new Error("a get of a deleted key returned an object");
    });
  } finally {
    await cleanup(region);
  }
}
process.exit(failures);
