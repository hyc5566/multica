// @vitest-environment node
import { expect, it } from "vitest";
import { applyLocaleOverlay } from "./locale-overlay";

it("applies glossary rules only to prose and gives complete overrides priority", () => {
  const base = {
    common: {
      existing: "{{執行時}}的執行時間與執行時",
      overridden: "舊的執行時",
      nested: { original: "執行時" },
    },
  };
  const changes: string[] = [];
  const result = applyLocaleOverlay(base, {
    glossary: [{ from: "執行時", to: "執行環境", except: ["執行時間"] }],
    overrides: {
      "common:overridden": { upstream: "執行時", translation: "完整譯文" },
      "common:removed": { upstream: "已刪除", translation: "孤立譯文" },
    },
    additions: { common: { nested: { original: "衝突譯文", added: "新增執行時" } } },
  }, ({ key }) => changes.push(key));

  expect(result.resources).toEqual({
    common: {
      existing: "{{執行時}}的執行時間與執行環境",
      overridden: "完整譯文",
      nested: { original: "執行環境", added: "新增執行時" },
    },
  });
  expect(base.common.nested).toEqual({ original: "執行時" });
  expect(result.staleOverrides).toEqual(["common:overridden"]);
  expect(result.orphanOverrides).toEqual(["common:removed"]);
  expect(result.collidingAdditions).toEqual(["common:nested.original"]);
  expect(changes).toEqual(["common:existing", "common:nested.original"]);
});
