import type { LocaleResources } from "./types";
export { default as taiwanGlossary } from "./zh-tw-glossary.json";

type GlossaryRule = {
  from: string;
  to: string;
  except?: readonly string[];
};

type Override = { upstream: string; translation: string };
export type GlossaryChange = { key: string; upstream: string; translation: string };
type Overlay = {
  glossary?: readonly GlossaryRule[];
  overrides?: Record<string, Override>;
  additions?: LocaleResources;
};

const INTERPOLATION = /\{\{[^{}]+\}\}/g;

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function createGlossaryTranslator(glossary: readonly GlossaryRule[]) {
  const rules = new Map(
    glossary.filter(({ from, to }) => from && from !== to).map((rule) => [rule.from, rule]),
  );
  if (rules.size === 0) return (text: string) => text;

  const terms = [...rules.keys()].sort((a, b) => b.length - a.length);
  const pattern = new RegExp(
    [INTERPOLATION.source, ...terms.map(escapeRegExp)].join("|"),
    "g",
  );
  return (text: string) => {
    let result = "";
    let cursor = 0;
    let endsWithInsertedLatin = false;

    function append(part: string, replacement = false) {
      if (!part) return;
      const startsWithInsertedLatin = replacement && /^[A-Za-z0-9]/.test(part);
      if (
        (startsWithInsertedLatin && /\p{Script=Han}$/u.test(result)) ||
        (endsWithInsertedLatin && (/^\p{Script=Han}/u.test(part) || startsWithInsertedLatin))
      ) {
        result += " ";
      }
      result += part;
      endsWithInsertedLatin = replacement && /[A-Za-z0-9]$/.test(part);
    }

    for (const match of text.matchAll(pattern)) {
      const term = match[0];
      const index = match.index!;
      const rule = rules.get(term);
      if (!rule) continue;
      const excluded = rule.except?.some((phrase) => {
        const start = text.lastIndexOf(phrase, index);
        return start !== -1 && index + term.length <= start + phrase.length;
      });
      if (excluded) continue;
      append(text.slice(cursor, index));
      append(rule.to, true);
      cursor = index + term.length;
    }
    append(text.slice(cursor));
    return result;
  };
}

function isDictionary(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === "object" && !Array.isArray(value);
}

export function applyLocaleOverlay(
  base: LocaleResources,
  { glossary = [], overrides = {}, additions = {} }: Overlay,
  onGlossaryChange?: (change: GlossaryChange) => void,
) {
  const translate = createGlossaryTranslator(glossary);
  const staleOverrides: string[] = [];
  const orphanOverrides = new Set(Object.keys(overrides));
  const collidingAdditions: string[] = [];

  function merge(
    dictionary: Record<string, unknown>,
    extra: Record<string, unknown>,
    prefix: string,
  ): Record<string, unknown> {
    const result = { ...extra };
    for (const [key, value] of Object.entries(dictionary)) {
      const path = prefix + key;
      const extraValue = Object.hasOwn(extra, key) ? extra[key] : undefined;
      if (isDictionary(value) && (extraValue === undefined || isDictionary(extraValue))) {
        result[key] = merge(value, extraValue ?? {}, path + ".");
        continue;
      }
      if (extraValue !== undefined) collidingAdditions.push(path);
      if (typeof value !== "string") {
        result[key] = value;
        continue;
      }
      if (Object.hasOwn(overrides, path)) {
        const override = overrides[path]!;
        orphanOverrides.delete(path);
        if (override.upstream !== value) staleOverrides.push(path);
        result[key] = override.translation;
        continue;
      }
      const translation = translate(value);
      if (translation !== value) onGlossaryChange?.({ key: path, upstream: value, translation });
      result[key] = translation;
    }
    return result;
  }

  const resources: LocaleResources = { ...additions };
  for (const [namespace, dictionary] of Object.entries(base)) {
    resources[namespace] = merge(dictionary, additions[namespace] ?? {}, namespace + ":");
  }

  return { resources, staleOverrides, orphanOverrides: [...orphanOverrides], collidingAdditions };
}
