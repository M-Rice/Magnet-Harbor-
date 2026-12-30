import { describe, it, expect } from "vitest";
import { validMagnet, bytes, duration } from "./format";
describe("magnet prevalidation", () => {
  it("supports query ordering, encoding, base32 and uppercase keys", () => {
    expect(
      validMagnet("magnet:?dn=Demo&XT=urn%3Abtih%3A" + "AB12".repeat(10)),
    ).toBe(true);
    expect(
      validMagnet("magnet:?xt=urn:btih:ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"),
    ).toBe(true);
  });
  it("rejects unrelated schemes and invalid hashes", () => {
    expect(
      validMagnet("https://example.org/?xt=urn:btih:" + "a".repeat(40)),
    ).toBe(false);
    expect(validMagnet("magnet:?xt=urn:btih:" + "g".repeat(40))).toBe(false);
    expect(validMagnet("magnet:?xt=urn:btmh:1234")).toBe(false);
  });
});
describe("display formatting", () => {
  it("keeps missing durations explicit", () => {
    expect(duration()).toBe("等待节点");
    expect(duration(61)).toBe("2 分钟");
    expect(bytes(1024)).toBe("1 KiB");
    expect(bytes(0)).toBe("0 B");
  });
});
