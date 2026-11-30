import { describe, expect, it } from "vitest";
import {
  DENSITY_FONT_SIZE,
  DENSITY_ROW_HEIGHT,
  readDensity,
  writeDensity,
} from "./density";

/**
 * Kiem tra che do mat do bang (docs/07 §2.4).
 */

describe("che do mat do", () => {
  it("dung kich thuoc dong theo docs/07 §2.4", () => {
    expect(DENSITY_ROW_HEIGHT.compact).toBe(36);
    expect(DENSITY_ROW_HEIGHT.comfortable).toBe(46);
    expect(DENSITY_FONT_SIZE.compact).toBe(13);
    expect(DENSITY_FONT_SIZE.comfortable).toBe(14);
  });

  it("mac dinh la comfortable khi chua luu", () => {
    localStorage.clear();
    expect(readDensity()).toBe("comfortable");
  });

  it("doc lai gia tri da luu", () => {
    writeDensity("compact");
    expect(readDensity()).toBe("compact");
    writeDensity("comfortable");
    expect(readDensity()).toBe("comfortable");
  });

  it("bo qua gia tri khong hop le", () => {
    localStorage.setItem("apex.density", "khong_hop_le");
    expect(readDensity()).toBe("comfortable");
  });
});