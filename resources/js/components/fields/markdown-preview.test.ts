import assert from "node:assert/strict"
import { test } from "node:test"

import { markdownLines } from "./markdown-preview-data.ts"

await test("parses headings and safe links without interpreting HTML", () => {
  assert.deepEqual(
    markdownLines("# Hello\n[site](https://example.com) <img src=x>"),
    [
      { heading: 1, parts: ["Hello"] },
      {
        heading: 0,
        parts: [{ label: "site", href: "https://example.com" }, " <img src=x>"],
      },
    ],
  )
})

await test("parses strong emphasis without interpreting markup", () => {
  assert.deepEqual(
    markdownLines("# **sale** now\nBefore **<img src=x>** and **more** after"),
    [
      { heading: 1, parts: [{ strong: "sale" }, " now"] },
      {
        heading: 0,
        parts: [
          "Before ",
          { strong: "<img src=x>" },
          " and ",
          { strong: "more" },
          " after",
        ],
      },
    ],
  )
})

await test("keeps incomplete and empty emphasis literal and preserves links", () => {
  for (const input of ["**sale", "sale**", "****"]) {
    assert.deepEqual(markdownLines(input), [{ heading: 0, parts: [input] }])
  }

  assert.deepEqual(markdownLines("**sale** [site](https://example.com)"), [
    {
      heading: 0,
      parts: [
        { strong: "sale" },
        " ",
        { label: "site", href: "https://example.com" },
      ],
    },
  ])
})

await test("keeps unsafe links as text", () => {
  for (const href of [
    "javascript:alert(1)",
    "data:text/html,x",
    "//evil.test",
    "\\\\evil.test",
  ]) {
    const input = `[bad](${href})`
    assert.deepEqual(markdownLines(input), [{ heading: 0, parts: [input] }])
  }
})

await test("keeps fenced HTML examples literal until a matching fence", () => {
  const lines = [
    "````html",
    "# **not a heading**",
    "```",
    "[literal](/path) <script>alert(1)</script>",
    "~~~~",
    "````",
  ]

  assert.deepEqual(markdownLines([...lines, "# End"].join("\n")), [
    ...lines.map((line) => ({ heading: 0, parts: [line] })),
    { heading: 1, parts: ["End"] },
  ])
  assert.deepEqual(markdownLines("  ~~~html\n[example](/path)"), [
    { heading: 0, parts: ["  ~~~html"] },
    { heading: 0, parts: ["[example](/path)"] },
  ])
})
