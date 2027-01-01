import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.match(target.pathname, /^\/dashboard\/content\/[\w-]+\/create$/)

const browser = await chromium.launch()

try {
  const page = await browser.newPage()
  page.setDefaultTimeout(8000)
  await page.goto(target.href)
  const title = page.getByRole("textbox", { name: "Title (required)" })
  const notes = page.getByRole("textbox", { name: "Notes" })
  const body = page.getByRole("textbox", { name: "Body" })
  const blocks = page.getByRole("textbox", { name: "Blocks" })
  const save = page.getByRole("button", { name: "Save draft" })
  const multiline = "Café\n東京 🌿"
  await title.fill(multiline)
  await notes.fill(multiline)
  assert.equal(await title.inputValue(), "Café 東京 🌿")
  assert.equal(await notes.inputValue(), multiline)
  await title.fill("12345678901234567")
  assert.equal(await title.inputValue(), "1234567890123456")
  await title.fill("")
  await save.click()
  await page.getByText("Title is required.", { exact: true }).first().waitFor()
  assert.equal(await notes.inputValue(), multiline)
  await title.fill("Not allowed!")
  await save.click()
  await page
    .getByText("Value does not match the required format.", { exact: true })
    .first()
    .waitFor()
  assert.equal(await title.inputValue(), "Not allowed!")
  assert.equal(await notes.inputValue(), multiline)
  const literal = "**sale**"
  await title.fill(literal)
  await notes.fill(literal)
  await body.fill(literal)
  await blocks.click()
  await page.keyboard.insertText(literal)
  await save.click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()

  for (const input of [title, notes, body])
    assert.equal(await input.inputValue(), literal)
  assert.equal(await blocks.innerText(), literal)
  await page
    .getByLabel("Markdown preview")
    .locator("strong", { hasText: "sale" })
    .waitFor()
  console.info(
    "Unicode, field errors, literal text, Markdown and Blocks reopened correctly.",
  )
} finally {
  await browser.close()
}
