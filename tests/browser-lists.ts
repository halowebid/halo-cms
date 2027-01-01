import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.match(target.pathname, /^\/dashboard\/content\/[\w-]+\/create$/)

const browser = await chromium.launch()

try {
  const page = await browser.newPage()
  page.setDefaultTimeout(7000)
  await page.goto(target.href)
  const blocks = page.getByRole("textbox", { name: "Blocks" })

  const indent = page.getByRole("button", {
    name: "Indent list item",
    exact: true,
  })

  const outdent = page.getByRole("button", {
    name: "Outdent list item",
    exact: true,
  })

  const keyboard = page.keyboard
  await page
    .getByRole("textbox", { name: "Title (required)" })
    .fill("List check")
  await blocks.click()
  assert.ok(await indent.isDisabled())
  await keyboard.type("Following paragraph")
  await keyboard.press("Home")
  await keyboard.press("Enter")
  await keyboard.press("ArrowUp")
  await page
    .getByRole("toolbar")
    .getByRole("button", { name: "Numbered list" })
    .click()
  await keyboard.type("First")
  await keyboard.press("Enter")
  await keyboard.type("Second")
  assert.deepEqual(await blocks.locator("ol li").allTextContents(), [
    "First",
    "Second",
  ])
  await page
    .getByRole("toolbar")
    .getByRole("button", { name: "Bulleted list" })
    .click()
  assert.deepEqual(await blocks.locator("ul li").allTextContents(), [
    "First",
    "Second",
  ])
  await indent.click()
  assert.equal(await blocks.locator("ul ul li").innerText(), "Second")
  await outdent.click()
  assert.equal(await blocks.locator("ul ul").count(), 0)
  await keyboard.press("ArrowLeft")
  await keyboard.press("Enter")
  assert.deepEqual(await blocks.locator("ul li").allTextContents(), [
    "First",
    "Secon",
    "d",
  ])
  await keyboard.press("End")
  await keyboard.press("Enter")
  await keyboard.press("Enter")
  await keyboard.type("After")
  assert.deepEqual(await blocks.locator("p").allTextContents(), [
    "After",
    "Following paragraph",
  ])
  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  await blocks.locator("ul").waitFor()
  assert.deepEqual(await blocks.locator("ul li").allTextContents(), [
    "First",
    "Secon",
    "d",
  ])
  assert.deepEqual(await blocks.locator("p").allTextContents(), [
    "After",
    "Following paragraph",
  ])
  console.info("List conversion, nesting, split, exit and reload passed.")
} finally {
  await browser.close()
}
