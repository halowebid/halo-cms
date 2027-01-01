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
  const editor = page.getByRole("textbox", { name: "Blocks" })
  const trigger = page.getByRole("button", { name: "Insert or edit link" })
  const url = page.getByRole("textbox", { name: "Link URL" })
  const label = page.getByRole("textbox", { name: "Link label" })
  const apply = page.getByRole("button", { name: "Apply link" })
  const link = editor.locator("a")
  await page
    .getByRole("textbox", { name: "Title (required)" })
    .fill("Link check")
  await editor.click()
  await page.keyboard.type("Guide")
  await page.keyboard.press("Shift+Home")
  await trigger.click()

  for (const invalid of [
    "ftp://example.com",
    "javascript:alert(1)",
    "//example.com",
    "/\\example.com",
  ]) {
    await url.fill(invalid)
    await apply.click()
    await page
      .getByRole("alert")
      .filter({ hasText: "Enter a valid link" })
      .waitFor()
    assert.equal(await link.count(), 0)
  }

  await url.fill("/guide")
  await apply.click()
  assert.equal(await link.getAttribute("href"), "/guide")
  assert.equal(await link.innerText(), "Guide")
  await editor.focus()
  await page.keyboard.press("Home")
  await page.keyboard.press("ArrowRight")
  await trigger.click()
  assert.equal(await url.inputValue(), "/guide")
  await label.fill("Start")
  await url.fill("#start")
  await page.getByRole("checkbox", { name: "Open in new tab" }).click()
  await apply.click()
  assert.equal(await link.getAttribute("href"), "#start")
  assert.equal(await link.getAttribute("target"), "_blank")
  assert.equal(await link.innerText(), "Start")
  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  assert.equal(await link.getAttribute("href"), "#start")
  await editor.focus()
  await page.keyboard.press("Home")
  await page.keyboard.press("ArrowRight")
  await trigger.click()
  await url.fill("/cancel")
  await page.getByRole("button", { name: "Cancel", exact: true }).click()
  assert.equal(await link.getAttribute("href"), "#start")
  await trigger.click()
  assert.equal(await url.inputValue(), "#start")
  await page.getByRole("button", { name: "Remove", exact: true }).click()
  assert.equal(await link.count(), 0)
  assert.equal(await editor.innerText(), "Start")
  await editor.focus()
  await page.keyboard.press("Control+a")
  await page.evaluate(() =>
    navigator.clipboard.writeText("https://example.com/guide"),
  )
  await page.keyboard.press("Control+v")
  assert.equal(await link.getAttribute("href"), "https://example.com/guide")
  console.info(
    "Link validation, label, destination, target, reload, cancellation, unlink and paste passed.",
  )
} finally {
  await browser.close()
}
