import { describe, expect, it } from "vitest";
import {
  CAPABILITY,
  FEATURE_FLAG,
  can,
  isFeatureEnabled,
  type Manifest,
} from "./types";

/**
 * Kiem tra quyet dinh quyen va co tinh nang.
 *
 * Quy tac quan trong: quyen phai den tu manifest, khong suy luan tu cap bac.
 * Test khoang nay bao dam ham `can` khong tra true khi manifest rong hoac
 * quyen khong duoc backend cap.
 */

const manifestBase: Manifest = {
  portal: "crm",
  user: {
    id: "8f1a4f2c-2c1f-4a3a-9d6e-1b2c3d4e5f60",
    level: 5,
    level_code: "L5",
    department_function: "SALES",
    org_path: "t1.d2.b3.p4.g5",
    employee_code: "APX-000182",
    full_name: "Nguyen Van A",
  },
  navigation: [],
  permissions: {
    [CAPABILITY.leadReadOwn]: true,
    [CAPABILITY.poolClaim]: true,
    [CAPABILITY.distributionConfigure]: false,
  },
  feature_flags: {
    [FEATURE_FLAG.internalMessaging]: false,
    [FEATURE_FLAG.ocrBienLai]: true,
  },
  density: "compact",
};

describe("can", () => {
  it("tra true khi backend cap quyen", () => {
    expect(can(manifestBase, CAPABILITY.leadReadOwn)).toBe(true);
    expect(can(manifestBase, CAPABILITY.poolClaim)).toBe(true);
  });

  it("tra false khi backend tu cho quyen khong duoc cap", () => {
    expect(can(manifestBase, CAPABILITY.distributionConfigure)).toBe(false);
  });

  it("tra false khi capability khong co trong manifest", () => {
    expect(can(manifestBase, CAPABILITY.hrManage)).toBe(false);
  });

  it("tra false khi manifest chua tai", () => {
    expect(can(null, CAPABILITY.leadReadOwn)).toBe(false);
  });

  it("khong bao gio tra true chi vi cap bac cao", () => {
    // Level 5 khong duoc cap quyet dinh cap he thong ma van phai false.
    const manifest = manifestBase;
    expect(manifest.user.level).toBe(5);
    expect(can(manifest, CAPABILITY.hrManage)).toBe(false);
    expect(can(manifest, CAPABILITY.auditInspect)).toBe(false);
  });
});

describe("isFeatureEnabled", () => {
  it("tra true khi co tinh nang dang bat", () => {
    expect(isFeatureEnabled(manifestBase, FEATURE_FLAG.ocrBienLai)).toBe(true);
  });

  it("tra false khi co tinh nang dang tat", () => {
    expect(isFeatureEnabled(manifestBase, FEATURE_FLAG.internalMessaging)).toBe(false);
  });

  it("tra false khi manifest chua tai", () => {
    expect(isFeatureEnabled(null, FEATURE_FLAG.ocrBienLai)).toBe(false);
  });
});