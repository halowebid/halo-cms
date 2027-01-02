import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.match(target.pathname, /^\/dashboard\/content\/[\w-]+\/create$/)

const browser = await chromium.launch()

try {
  const page = await browser.newPage({
    permissions: ["clipboard-read", "clipboard-write"],
  })

  page.setDefaultTimeout(6000)
  await page.goto(target.href)
  const editor = page.getByRole("textbox", { name: "Body" })
  const toolbar = page.getByRole("group", { name: "Markdown formatting" })

  const insert = toolbar.getByRole("button", {
    name: "Insert media",
    exact: true,
  })

  const portrait = toolbar.getByRole("button", {
    name: process.argv[3] ?? "E11 Green",
    exact: true,
  })

  const guide = toolbar.getByRole("button", {
    name: process.argv[4] ?? "E25 Guide",
    exact: true,
  })

  await page
    .getByRole("textbox", { name: "Title (required)" })
    .fill("Media links")
  await editor.fill("BeforeAfter")
  await editor.press("Home")

  for (let i = 0; i < 6; i++) await editor.press("ArrowRight")
  await insert.click()
  await portrait.click()
  await page.keyboard.type("Portrait")
  assert.match(
    await editor.inputValue(),
    /^Before !\[Portrait\]\(\/dashboard\/media\/assets\/[\w-]+\/file\) After$/u,
  )
  await editor.press("End")
  await insert.click()
  await guide.click()
  await page.keyboard.type("Download")
  const source = await editor.inputValue()
  assert.match(
    source,
    / After \[Download\]\(\/dashboard\/media\/assets\/[\w-]+\/file\)$/u,
  )
  const save = page.getByRole("button", { name: "Save draft" })
  await save.click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  assert.equal(await editor.inputValue(), source)
  await editor.fill("No links")
  await Promise.all([
    page.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        !response.url().includes("autosave"),
    ),
    save.click(),
  ])
  await page.reload()
  assert.equal(await editor.inputValue(), "No links")
  await insert.click()
  await portrait.waitFor()
  await guide.waitFor()
  console.info(
    "Media insertion, focus, label edits, reload and removal passed.",
  )
} finally {
  await browser.close()
}
