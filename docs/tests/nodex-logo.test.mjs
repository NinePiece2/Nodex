import assert from "node:assert/strict";
import { test } from "node:test";
import { nodexLogoSvg, nodexMarkDataUrl, nodexMarkSvg } from "../lib/nodex-logo.ts";

test("the sidebar image uses the same SVG as the favicon", () => {
  const prefix = "data:image/svg+xml,";
  assert.ok(nodexMarkDataUrl.startsWith(prefix));
  assert.equal(decodeURIComponent(nodexMarkDataUrl.slice(prefix.length)), nodexMarkSvg);
});

test("the wordmark includes the same mark as the favicon", () => {
  const artwork = nodexMarkSvg.slice(nodexMarkSvg.indexOf(">") + 1, nodexMarkSvg.lastIndexOf("</svg>")).trim();
  assert.ok(artwork);
  assert.ok(nodexLogoSvg.includes(artwork));
});
