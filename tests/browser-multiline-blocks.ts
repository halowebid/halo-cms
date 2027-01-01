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

  page.setDefaultTimeout(6500)
  const source = "one\ntwo\nthree"

  for (const [label, tag] of [
    ["Quote", "blockquote"],
    ["Code block", "code"],
  ] as const) {
    await page.goto(target.href)
    const editor = page.getByRole("textbox", { name: "Blocks" })
    await page.getByRole("textbox", { name: "Title (required)" }).fill(label)
    await editor.click()
    await page.getByRole("combobox", { name: "Text style" }).click()
    await page.getByRole("option", { name: label, exact: true }).click()

    if (tag === "code") {
      await page.getByRole("combobox", { name: "Code language" }).click()
      await page
        .getByRole("option", { name: "JavaScript", exact: true })
        .click()
    }

    await page.evaluate((text) => navigator.clipboard.writeText(text), source)
    await page.keyboard.press("Control+v")
    await editor.getByText(/three/).first().waitFor()
    const block = editor.locator(tag)
    assert.equal(await block.innerText(), source)
    await page.keyboard.press("Enter")
    await page.keyboard.press("Enter")
    await page.keyboard.type("Outside")
    assert.equal(await block.innerText(), source)
    assert.equal(await editor.locator("p").innerText(), "Outside")
    await page.getByRole("button", { name: "Save draft" }).click()
    await page.waitForURL(/\/edit(?:\?|$)/)
    await page.reload()
    assert.equal(await block.innerText(), source)
    assert.equal(await editor.locator("p").innerText(), "Outside")

    if (tag === "code") {
      await block.click()
      await page
        .getByRole("combobox", { name: "Code language" })
        .getByText("JavaScript")
        .waitFor()
    }

    console.info(`${label} preserved three lines and exited to a paragraph.`)
  }
} finally {
  await browser.close()
}
