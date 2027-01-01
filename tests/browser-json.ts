import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.match(target.pathname, /^\/dashboard\/content\/[\w-]+\/create$/)

const browser = await chromium.launch()

try {
  const page = await browser.newPage()
  page.setDefaultTimeout(6000)
  await page.goto(target.href)
  const input = page.getByRole("textbox", { name: "Payload", exact: true })
  const save = page.getByRole("button", { name: "Save draft" })
  await page
    .getByRole("textbox", { name: "Title", exact: true })
    .fill("JSON check")
  await input.fill('{"ok":true}')
  await input.fill('{"ok":')
  await save.click()
  await page.getByText("Enter valid JSON.", { exact: true }).waitFor()
  assert.equal(page.url(), target.href)
  const source = '{"unlisted":[null,0,false],"__proto__":{"label":"kept"}}'
  await input.fill(source)
  await save.click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  assert.deepEqual(JSON.parse(await input.inputValue()), JSON.parse(source))
  const writes: string[] = []
  page.on("request", (request) => {
    if (
      request.method() !== "GET" &&
      request.url().includes("/dashboard/content/")
    )
      writes.push(request.url())
  })
  await input.fill("[1]")
  await input.fill("[1,")
  await input.blur()
  await page.getByText("Enter valid JSON.", { exact: true }).waitFor()
  await page.waitForTimeout(2500)
  assert.deepEqual(writes, [])

  for (const raw of [
    '[1,"two",null]',
    "false",
    "0",
    '"text"',
    "null",
    "42",
    "",
  ]) {
    await input.fill(raw)

    const response = page.waitForResponse(
      (result) => result.request().method() === "PATCH",
    )

    await save.click()
    assert.equal((await response).status(), 303)
    await page.reload()
    const text = await input.inputValue()

    if (raw === "" || raw === "null") assert.equal(text, "")
    else assert.deepEqual(JSON.parse(text), JSON.parse(raw))
  }

  console.info(
    "JSON round trips, clears and invalid manual and automatic saves passed.",
  )
} finally {
  await browser.close()
}
