import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.equal(target.origin, "http://127.0.0.1:18938")

assert.equal(target.pathname, "/dashboard/users")

const password = readFileSync(0, "utf8").trim()

assert.match(password, /^[0-9a-f]{32}$/u)

const browser = await chromium.launch()

try {
  const page = await browser.newPage()

  page.setDefaultTimeout(8000)
  await page.goto(target.href)
  await page.locator('input[name="email"]').fill("admin@example.com")
  await page.locator('input[name="password"]').fill(password)
  await page.locator('input[name="password"]').press("Enter")
  await page.waitForURL(/\/dashboard(?:\/users)?$/u)
  await page.goto(target.href)

  const row = page
    .locator("form")
    .filter({ hasText: "second@example.com" })
    .filter({ hasText: "Save user" })

  const name = row.getByRole("textbox", { name: "Name", exact: true })
  const access = row.getByRole("combobox", { name: "Access" })

  await row.getByText("Name", { exact: true }).click()
  assert.equal(
    await name.evaluate((input) => input === document.activeElement),
    true,
  )
  await name.fill("Unsaved")
  await access.click()
  await page.getByRole("option", { name: "Deactivated" }).click()
  await row.getByRole("button", { name: "Cancel", exact: true }).click()
  assert.equal(await name.inputValue(), "Second")
  assert.match(await access.innerText(), /Active/u)
  await page.reload()
  assert.equal(await name.inputValue(), "Second")
  await name.fill("Saved name")
  await access.click()
  await page.getByRole("option", { name: "Deactivated" }).click()
  await row.getByRole("button", { name: "Save user" }).click()
  await row.getByRole("heading", { name: "Saved name" }).waitFor()
  await page.reload()
  assert.equal(await name.inputValue(), "Saved name")
  assert.match(await access.innerText(), /Deactivated/u)
  await page.getByRole("heading", { name: "First", exact: true }).waitFor()
  console.info("Staff labels, cancel, save, deactivation and reload passed.")
} finally {
  await browser.close()
}
