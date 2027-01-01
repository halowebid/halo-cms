import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.match(target.pathname, /^\/dashboard\/content\/[\w-]+\/create$/)

const values = [
  ["Event date", "2028-02-29"],
  ["Doors open", "00:15"],
  ["Starts at local value", "2028-02-29T00:30"],
  ["Starts at timezone", "Asia/Kathmandu"],
] as const

const browser = await chromium.launch()

try {
  const editor = await browser.newPage({ timezoneId: "Pacific/Kiritimati" })
  await editor.goto(target.href)

  for (const [name, value] of values) {
    await editor.getByLabel(name).fill(value)
  }

  await editor.getByRole("button", { name: "Save draft" }).click()
  await editor.waitForURL(/\/edit(?:\?|$)/)

  const reader = await browser.newPage({ timezoneId: "Pacific/Honolulu" })
  await reader.goto(editor.url())

  for (const [name, value] of values) {
    assert.equal(await reader.getByLabel(name).inputValue(), value)
  }

  await reader.screenshot({
    path: process.argv[3] ?? "/tmp/halo-calendar.png",
    fullPage: true,
  })
  console.info("Calendar fields survived reopening from UTC+14 in UTC-10.")
} finally {
  await browser.close()
}
