export type Po = {
  readonly headers: Map<string, string>;
  readonly messages: Map<string, string>;
};

export type Choice = {
  readonly name: string;
  readonly type: string;
  readonly keys: string[];
};

export type Shape = {
  readonly placeholders: string[];
  readonly choices: Choice[];
};

export type Target = {
  readonly locale: string;
  readonly machineTranslated: boolean;
};

function unquote(line: string): string {
  const body = line.slice(line.indexOf('"') + 1, line.lastIndexOf('"'));
  return body.replace(/\\(.)/g, (_, c: string) => {
    if (c === "n") return "\n";
    if (c === "t") return "\t";
    return c;
  });
}

export function parsePo(text: string): Po {
  const entries: Array<{ id: string; str: string }> = [];
  let field: "id" | "str" | undefined;
  let current = { id: "", str: "" };
  const flush = () => {
    if (field !== undefined) entries.push(current);
    current = { id: "", str: "" };
    field = undefined;
  };
  for (const line of text.split(/\r?\n/)) {
    if (line.startsWith("msgid ")) {
      flush();
      field = "id";
      current.id = unquote(line);
    } else if (line.startsWith("msgstr ")) {
      field = "str";
      current.str = unquote(line);
    } else if (line.startsWith('"') && field !== undefined) {
      current[field] += unquote(line);
    } else if (line.trim() === "") {
      flush();
    }
  }
  flush();
  const headers = new Map<string, string>();
  const messages = new Map<string, string>();
  for (const { id, str } of entries) {
    if (id !== "") {
      messages.set(id, str);
      continue;
    }
    for (const header of str.split("\n")) {
      const at = header.indexOf(":");
      if (at > 0) {
        headers.set(header.slice(0, at).trim(), header.slice(at + 1).trim());
      }
    }
  }
  return { headers, messages };
}

const choiceTypes = new Set(["plural", "select", "selectordinal"]);

class IcuReader {
  readonly placeholders = new Set<string>();
  readonly choices: Choice[] = [];
  private readonly text: string;
  private at = 0;

  constructor(text: string) {
    this.text = text;
  }

  read(): void {
    this.message(false);
  }

  private message(nested: boolean): void {
    const s = this.text;
    while (this.at < s.length) {
      const c = s[this.at];
      if (c === "'") {
        this.apostrophe(nested);
      } else if (c === "{") {
        this.at++;
        this.argument();
      } else if (c === "}" && nested) {
        return;
      } else {
        this.at++;
      }
    }
  }

  private apostrophe(nested: boolean): void {
    const s = this.text;
    const next = s[this.at + 1];
    if (next === "'") {
      this.at += 2;
      return;
    }
    if (next === "{" || next === "}" || (nested && next === "#")) {
      const end = s.indexOf("'", this.at + 1);
      this.at = end < 0 ? s.length : end + 1;
      return;
    }
    this.at++;
  }

  private until(stops: string): string {
    const s = this.text;
    const start = this.at;
    while (this.at < s.length && !stops.includes(s[this.at] ?? "")) this.at++;
    return s.slice(start, this.at).trim();
  }

  private argument(): void {
    const name = this.until(",}");
    if (this.text[this.at] === "}") {
      this.at++;
      this.placeholders.add(name);
      return;
    }
    this.at++;
    const type = this.until(",}");
    if (!choiceTypes.has(type)) {
      this.placeholders.add(`${name}:${type}`);
      this.skipArgument();
      return;
    }
    this.placeholders.add(`${name}:${type}`);
    if (this.text[this.at] === ",") this.at++;
    const keys: string[] = [];
    for (;;) {
      const key = this.until("{}");
      if (this.text[this.at] !== "{") {
        this.at++;
        break;
      }
      this.at++;
      const option = key.replace(/^offset:\s*\d+\s*/, "");
      if (!option.startsWith("=")) keys.push(option);
      this.message(true);
      this.at++;
    }
    this.choices.push({ name, type, keys: keys.sort() });
  }

  private skipArgument(): void {
    let depth = 1;
    while (this.at < this.text.length && depth > 0) {
      const c = this.text[this.at];
      if (c === "{") depth++;
      if (c === "}") depth--;
      this.at++;
    }
  }
}

export function icuShape(message: string): Shape {
  const reader = new IcuReader(message);
  reader.read();
  return {
    placeholders: [...reader.placeholders].sort(),
    choices: reader.choices,
  };
}

function braces(names: string[]): string {
  return `{${names.join(", ")}}`;
}

function sameList(a: readonly string[], b: readonly string[]): boolean {
  return a.length === b.length && a.every((v, i) => v === b[i]);
}

function messageProblems(
  id: string,
  source: string,
  target: string,
  locale: string,
): string[] {
  const want = icuShape(source);
  const got = icuShape(target);
  if (!sameList(want.placeholders, got.placeholders)) {
    return [
      `"${id}": placeholders ${braces(got.placeholders)} differ from ${braces(want.placeholders)}`,
    ];
  }
  const categories = new Intl.PluralRules(locale)
    .resolvedOptions()
    .pluralCategories.slice()
    .sort();
  const problems: string[] = [];
  for (const choice of got.choices) {
    if (choice.type === "plural" && !sameList(choice.keys, categories)) {
      problems.push(
        `"${id}": plural {${choice.name}} has ${choice.keys.join(", ")}; ${locale} needs ${categories.join(", ")}`,
      );
    }
    const from = want.choices.find((c) => c.name === choice.name);
    if (
      choice.type === "select" &&
      from !== undefined &&
      !sameList(choice.keys, from.keys)
    ) {
      problems.push(
        `"${id}": select {${choice.name}} has ${choice.keys.join(", ")}; the source has ${from.keys.join(", ")}`,
      );
    }
  }
  return problems;
}

export function catalogProblems(
  sourceText: string,
  targetText: string,
  { locale, machineTranslated }: Target,
): string[] {
  const source = parsePo(sourceText);
  const target = parsePo(targetText);
  const problems: string[] = [];
  if (
    machineTranslated &&
    target.headers.get("X-Machine-Translated") !== "yes"
  ) {
    problems.push("header: missing X-Machine-Translated: yes");
  }
  for (const [id, english] of source.messages) {
    const translated = target.messages.get(id);
    if (translated === undefined || translated === "") {
      problems.push(`"${id}": missing`);
      continue;
    }
    problems.push(...messageProblems(id, english, translated, locale));
  }
  for (const id of target.messages.keys()) {
    if (!source.messages.has(id)) {
      problems.push(`"${id}": not in the source catalog`);
    }
  }
  return problems;
}
