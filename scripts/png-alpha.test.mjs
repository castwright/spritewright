import assert from "node:assert/strict";
import { test } from "node:test";
import { deflateSync } from "node:zlib";
import { alphaShares } from "./png-alpha.mjs";

function chunk(type, body) {
  const length = Buffer.alloc(4);
  length.writeUInt32BE(body.length);
  return Buffer.concat([length, Buffer.from(type, "latin1"), body, Buffer.alloc(4)]); // the checksum isn't read
}

function png(width, height, color, rows) {
  const head = Buffer.alloc(13);
  head.writeUInt32BE(width, 0);
  head.writeUInt32BE(height, 4);
  head.set([8, color, 0, 0, 0], 8);
  const data = deflateSync(Buffer.from(rows.flat()));
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", head),
    chunk("IDAT", data.subarray(0, 5)), // split, as big images are
    chunk("IDAT", data.subarray(5)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

const px = (alpha) => [9, 9, 9, alpha];

test("counts clear and opaque pixels under every row filter", () => {
  // Each row is alpha 0, 255, 128, 0 once its filter's undone.
  const rows = [
    [0, ...px(0), ...px(255), ...px(128), ...px(0)],
    [1, ...px(0), ...px(255), ...px(129), ...px(128)], // less the left
    [2, ...px(0), ...px(0), ...px(0), ...px(0)], // less the one above
    [3, ...px(0), ...px(128), ...px(193), ...px(192)], // less the mean of both
    [4, ...px(0), ...px(0), ...px(0), ...px(0)], // less Paeth's pick
  ];
  assert.deepEqual(alphaShares(png(4, 5, 6, rows)), { clear: 0.5, opaque: 0.25 });
});

test("a PNG with no alpha channel is opaque", () => {
  assert.deepEqual(alphaShares(png(1, 1, 2, [[0, 1, 2, 3]])), { clear: 0, opaque: 1 });
});

test("refuses what it can't read", () => {
  assert.throws(() => alphaShares(Buffer.from("<html>not a picture")), /not a PNG/);
  assert.throws(() => alphaShares(png(1, 1, 3, [[0, 0]])), /color type 3/);
});
