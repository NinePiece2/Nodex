import assert from "node:assert/strict";
import { test } from "node:test";
import { GET } from "../app/api/github-stars/route.ts";

test("GitHub star count handles authentication and upstream failures", async (t) => {
  const originalFetch = globalThis.fetch;
  const originalToken = process.env.GITHUB_TOKEN;
  const originalError = console.error;
  t.after(() => {
    globalThis.fetch = originalFetch;
    console.error = originalError;
    if (originalToken === undefined) delete process.env.GITHUB_TOKEN;
    else process.env.GITHUB_TOKEN = originalToken;
  });
  console.error = () => {};

  await t.test("returns zero stars and sends the configured token", async () => {
    process.env.GITHUB_TOKEN = "test-token";
    globalThis.fetch = async (_url, options) => {
      assert.equal(options.headers.get("Authorization"), "Bearer test-token");
      return Response.json({ stargazers_count: 0 });
    };

    const response = await GET();
    assert.equal(response.status, 200);
    assert.deepEqual(await response.json(), { stars: 0 });
    assert.match(response.headers.get("cache-control"), /max-age=300/);
  });

  await t.test("handles an unavailable repository without caching the failure", async () => {
    delete process.env.GITHUB_TOKEN;
    globalThis.fetch = async (_url, options) => {
      assert.equal(options.headers.has("Authorization"), false);
      return new Response(null, { status: 404 });
    };

    const response = await GET();
    assert.equal(response.status, 502);
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.deepEqual(await response.json(), { error: "GitHub star count unavailable" });
  });

  await t.test("rejects malformed star counts", async () => {
    globalThis.fetch = async () => Response.json({ stargazers_count: "0" });

    const response = await GET();
    assert.equal(response.status, 502);
    assert.equal(response.headers.get("cache-control"), "no-store");
  });
});
