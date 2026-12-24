import assert from "node:assert/strict";
import { test } from "node:test";

test("GitHub star count caching and upstream handling", async (t) => {
  const originalFetch = globalThis.fetch;
  const originalToken = process.env.GITHUB_TOKEN;
  const originalTtl = process.env.GITHUB_STARS_CACHE_TTL_SECONDS;
  const originalError = console.error;
  const originalNow = Date.now;
  t.after(() => {
    globalThis.fetch = originalFetch;
    console.error = originalError;
    Date.now = originalNow;
    if (originalToken === undefined) delete process.env.GITHUB_TOKEN;
    else process.env.GITHUB_TOKEN = originalToken;
    if (originalTtl === undefined) delete process.env.GITHUB_STARS_CACHE_TTL_SECONDS;
    else process.env.GITHUB_STARS_CACHE_TTL_SECONDS = originalTtl;
  });
  console.error = () => {};
  let now = 1_000_000;
  Date.now = () => now;

  await t.test("caches zero stars for the default 15 minutes", async () => {
    const { GET } = await import("../app/api/github-stars/route.ts?default");
    delete process.env.GITHUB_STARS_CACHE_TTL_SECONDS;
    process.env.GITHUB_TOKEN = "test-token";
    let calls = 0;
    globalThis.fetch = async (_url, options) => {
      assert.equal(options.headers.get("Authorization"), "Bearer test-token");
      calls++;
      return Response.json({ stargazers_count: calls - 1 });
    };

    let response = await GET();
    assert.equal(response.status, 200);
    assert.deepEqual(await response.json(), { stars: 0 });
    assert.equal(response.headers.get("cache-control"), "no-store");
    now += 899_999;
    assert.deepEqual(await (await GET()).json(), { stars: 0 });
    assert.equal(calls, 1);
    now++;
    assert.deepEqual(await (await GET()).json(), { stars: 1 });
    assert.equal(calls, 2);
  });

  await t.test("uses the configured lifetime and coalesces concurrent requests", async () => {
    const { GET } = await import("../app/api/github-stars/route.ts?configured");
    process.env.GITHUB_STARS_CACHE_TTL_SECONDS = "2";
    let calls = 0;
    globalThis.fetch = async () => {
      calls++;
      return Response.json({ stargazers_count: calls });
    };

    const responses = await Promise.all([GET(), GET(), GET()]);
    assert.deepEqual(await Promise.all(responses.map((response) => response.json())), [
      { stars: 1 }, { stars: 1 }, { stars: 1 },
    ]);
    assert.equal(calls, 1);
    now += 1999;
    assert.deepEqual(await (await GET()).json(), { stars: 1 });
    now++;
    assert.deepEqual(await (await GET()).json(), { stars: 2 });
  });

  await t.test("does not cache upstream errors or malformed counts", async () => {
    const { GET } = await import("../app/api/github-stars/route.ts?errors");
    delete process.env.GITHUB_TOKEN;
    globalThis.fetch = async (_url, options) => {
      assert.equal(options.headers.has("Authorization"), false);
      return new Response(null, { status: 404 });
    };

    let response = await GET();
    assert.equal(response.status, 502);
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.deepEqual(await response.json(), { error: "GitHub star count unavailable" });

    globalThis.fetch = async () => Response.json({ stargazers_count: "0" });
    response = await GET();
    assert.equal(response.status, 502);

    globalThis.fetch = async () => Response.json({ stargazers_count: 7 });
    assert.deepEqual(await (await GET()).json(), { stars: 7 });
  });

  await t.test("does not serve an expired count when refresh fails", async () => {
    const { GET } = await import("../app/api/github-stars/route.ts?expired");
    process.env.GITHUB_STARS_CACHE_TTL_SECONDS = "1";
    globalThis.fetch = async () => Response.json({ stargazers_count: 7 });
    assert.deepEqual(await (await GET()).json(), { stars: 7 });

    now += 1000;
    globalThis.fetch = async () => { throw new Error("network error"); };
    assert.equal((await GET()).status, 502);
    globalThis.fetch = async () => Response.json({ stargazers_count: 8 });
    assert.deepEqual(await (await GET()).json(), { stars: 8 });
  });

  await t.test("logs an invalid lifetime and uses the default", async () => {
    const { GET } = await import("../app/api/github-stars/route.ts?invalid-ttl");
    process.env.GITHUB_STARS_CACHE_TTL_SECONDS = "0";
    const errors = [];
    console.error = (...args) => errors.push(args);
    let calls = 0;
    globalThis.fetch = async () => Response.json({ stargazers_count: ++calls });

    await GET();
    assert.match(errors[0][0], /Invalid GITHUB_STARS_CACHE_TTL_SECONDS/);
    now += 899_999;
    assert.deepEqual(await (await GET()).json(), { stars: 1 });
    now++;
    assert.deepEqual(await (await GET()).json(), { stars: 2 });
  });
});
