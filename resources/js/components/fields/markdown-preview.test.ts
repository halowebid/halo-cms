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
