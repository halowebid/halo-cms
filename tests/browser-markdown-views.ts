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
  const preview = page.getByRole("region", { name: "Markdown preview" })
  const text = "# Hello\n**sale**\n```html\n[example](/url)\n```\nLast line"
  await page
    .getByRole("textbox", { name: "Title (required)" })
    .fill("Markdown views")
  await editor.fill(text)

  for (let i = 0; i < 2; i++) {
    await page.getByRole("button", { name: "Expand Markdown" }).click()
    assert.equal(await editor.getAttribute("rows"), "24")
    await page.getByRole("button", { name: "Preview only" }).click()
    assert.equal(await editor.isVisible(), false)
    assert.equal(await preview.locator("strong").innerText(), "sale")
    assert.equal(await preview.getByRole("link").count(), 0)
    await page.getByRole("button", { name: "Source only" }).click()
    assert.equal(await preview.isVisible(), false)
    await page.getByRole("button", { name: "Source and preview" }).click()
    await page.getByRole("button", { name: "Collapse Markdown" }).click()
    assert.equal(await editor.inputValue(), text)
  }

  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  assert.equal(await editor.inputValue(), text)
  console.info("Markdown preview, expansion and exact source reload passed.")
} finally {
  await browser.close()
}
