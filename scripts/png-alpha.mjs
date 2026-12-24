// How see-through a PNG screenshot is, using only what Node has built in.

import { inflateSync } from "node:zlib";

const SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

/** alphaShares is the share of a PNG's pixels, 0 to 1, that are fully clear and fully opaque. */
export function alphaShares(png) {
  if (!png.subarray(0, 8).equals(SIGNATURE)) throw new Error("not a PNG");
  let head = null;
  const data = [];
  for (let at = 8; at < png.length; ) {
    const length = png.readUInt32BE(at);
    const type = png.toString("latin1", at + 4, at + 8);
    const body = png.subarray(at + 8, at + 8 + length);
    if (type === "IHDR") head = body;
    if (type === "IDAT") data.push(body);
    at += length + 12; // length, type and checksum
  }
  const width = head.readUInt32BE(0);
  const height = head.readUInt32BE(4);
  const [depth, color, , , interlace] = head.subarray(8);
  if (depth === 8 && color === 2) return { clear: 0, opaque: 1 }; // RGB: no alpha at all
  if (depth !== 8 || color !== 6 || interlace !== 0) {
    throw new Error(`can't read this PNG: depth ${depth}, color type ${color}, interlace ${interlace}`);
  }

  // Every filter works on one channel at a time, so alpha can be undone alone.
  const raw = inflateSync(Buffer.concat(data));
  const stride = width * 4 + 1;
  let above = new Uint8Array(width);
  let clear = 0;
  let opaque = 0;
  for (let y = 0; y < height; y++) {
    const filter = raw[y * stride];
    const row = new Uint8Array(width);
    for (let x = 0; x < width; x++) {
      const left = x ? row[x - 1] : 0;
      const up = above[x];
      const corner = x ? above[x - 1] : 0;
      const a = (raw[y * stride + 4 + x * 4] + predict(filter, left, up, corner)) & 0xff;
      row[x] = a;
      if (a === 0) clear++;
      if (a === 255) opaque++;
    }
    above = row;
  }
  return { clear: clear / (width * height), opaque: opaque / (width * height) };
}

function predict(filter, left, up, corner) {
  switch (filter) {
    case 0:
      return 0;
    case 1:
      return left;
    case 2:
      return up;
    case 3:
      return (left + up) >> 1;
    case 4: {
      const p = left + up - corner;
      const [l, u, c] = [Math.abs(p - left), Math.abs(p - up), Math.abs(p - corner)];
      return l <= u && l <= c ? left : u <= c ? up : corner;
    }
  }
  throw new Error(`PNG row filter ${filter} doesn't exist`);
}
