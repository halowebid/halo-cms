import { nanoid } from "nanoid"
import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.match(target.pathname, /^\/dashboard\/content\/[\w-]+\/create$/)

const browser = await chromium.launch()

try {
  const page = await browser.newPage()
  await page.goto(target.href)
  const password = page.getByLabel(/Passcode/)
  const title = page.getByRole("textbox", { name: "Title", exact: true })
  const save = page.getByRole("button", { name: "Save draft" })
  assert.equal(await password.getAttribute("type"), "password")
  await title.fill("Locker check")
  const secret = nanoid(20)
  await password.fill(secret)
  assert.ok(!(await page.content()).includes(secret))
  await save.click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  assert.ok((await password.inputValue()).length === 0)
  assert.equal(await title.inputValue(), "Locker check")
  assert.ok(!(await page.content()).includes(secret))
  await title.fill("Edited locker")
  await Promise.all([
    page.waitForResponse((response) => response.request().method() === "PATCH"),
    save.click(),
  ])
  await page.reload()
  assert.equal(await title.inputValue(), "Edited locker")
  assert.ok((await password.inputValue()).length === 0)
  await page.screenshot({
    path: process.argv[3] ?? "/tmp/halo-password.png",
    fullPage: true,
  })
  console.info(
    "Masked input reopened blank. Title edit saved without re-entry.",
  )
} finally {
  await browser.close()
}
