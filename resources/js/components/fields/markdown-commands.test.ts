import assert from "node:assert/strict"
import { test } from "node:test"

import {
  markdownMedia,
  formatMarkdown,
  continueMarkdownList,
} from "./markdown-commands.ts"

void test("inline commands wrap selections and select placeholders", () => {
  for (const [command, expected] of [
    ["bold", "**word**"],
    ["italic", "_word_"],
    ["underline", "<u>word</u>"],
    ["strike", "~~word~~"],
    ["link", "[word](link)"],
  ] as const) {
    const selected = formatMarkdown("word", 0, 4, command)
    assert.equal(selected.text, expected)
    assert.equal(
      selected.text.slice(selected.selectionStart, selected.selectionEnd),
      "word",
    )
    const empty = formatMarkdown("", 0, 0, command)
    assert.equal(empty.text, expected)
    assert.equal(
      empty.text.slice(empty.selectionStart, empty.selectionEnd),
      "word",
    )
  }
})

void test("block commands cover selected lines without consuming the next line", () => {
  for (let level = 1; level <= 6; level++) {
    const edit = formatMarkdown("one\ntwo\nthree", 1, 8, `heading${level}`)
    assert.equal(
      edit.text,
      `${"#".repeat(level)} one\n${"#".repeat(level)} two`,
    )
    assert.equal(edit.start, 0)
    assert.equal(edit.end, 7)
  }

  assert.equal(
    formatMarkdown("  one\n  two", 0, 11, "quote").text,
    ">   one\n>   two",
  )
  assert.equal(formatMarkdown("one\ntwo", 0, 7, "bullet").text, "- one\n- two")
  assert.equal(
    formatMarkdown("one\ntwo", 0, 7, "numbered").text,
    "1. one\n2. two",
  )
  assert.equal(
    formatMarkdown("one\ntwo", 0, 7, "code").text,
    "```\none\ntwo\n```",
  )
  const empty = formatMarkdown("", 0, 0, "code")
  assert.equal(
    empty.text.slice(empty.selectionStart, empty.selectionEnd),
    "code",
  )
})

void test("enter continues lists and ends empty items", () => {
  assert.equal(continueMarkdownList("  - item", 8)?.text, "\n  - ")
  assert.equal(continueMarkdownList("3. item", 7)?.text, "\n4. ")
  assert.deepEqual(continueMarkdownList("  - ", 4), {
    start: 0,
    end: 4,
    text: "\n",
    selectionStart: 1,
    selectionEnd: 1,
  })
  assert.equal(continueMarkdownList("ordinary", 8), null)
})

void test("media uses a single editable label and keeps adjacent text", () => {
  const image = {
    name: "Portrait",
    altText: "A ](bad)\nface",
    isImage: true,
    url: "/dashboard/media/assets/one/file",
  }

  const edit = markdownMedia("aOLD b", 1, 4, image)
  assert.equal(
    edit.text,
    " ![A \\](bad) face](/dashboard/media/assets/one/file)",
  )
  assert.equal(
    edit.text.slice(edit.selectionStart, edit.selectionEnd),
    "A \\](bad) face",
  )
  assert.equal(
    markdownMedia("\nend", 1, 1, { ...image, isImage: false, name: "Guide" })
      .text,
    "[Guide](/dashboard/media/assets/one/file) ",
  )
})
