// Commit messages: one line, conventional, with a required scope.
// No body, no footer, and never a Co-Authored-By line.

const noCoAuthoredBy = (parsed) => {
  const raw = parsed.raw ?? "";
  const found = /^\s*co-authored-by\s*:/im.test(raw);
  return [!found, "Co-Authored-By lines are not allowed"];
};

export default {
  extends: ["@commitlint/config-conventional"],
  plugins: [
    {
      rules: {
        "no-co-authored-by": noCoAuthoredBy,
      },
    },
  ],
  rules: {
    "type-enum": [
      2,
      "always",
      ["feat", "fix", "refactor", "docs", "test", "chore", "ci", "build", "perf", "revert"],
    ],
    "scope-empty": [2, "never"],
    "scope-enum": [
      2,
      "always",
      [
        "api",
        "jobs",
        "ytdlp",
        "files",
        "config",
        "web",
        "docker",
        "ci",
        "docs",
        "plans",
        "agents",
        "tooling",
        "deps",
      ],
    ],
    "body-empty": [2, "always"],
    "footer-empty": [2, "always"],
    "no-co-authored-by": [2, "always"],
  },
};
