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
  await page
    .getByRole("textbox", { name: "Title (required)" })
    .fill("Block order")
  await editor.click()
  await page.evaluate(() =>
    navigator.clipboard.write([
      new ClipboardItem({
        "text/html": new Blob(
          ['<p><a href="/first">Same</a></p><p><a href="/second">Same</a></p>'],
          { type: "text/html" },
        ),
      }),
    ]),
  )
  await page.keyboard.press("Control+v")
  const links = editor.locator("a")
  await links.nth(1).waitFor()

  async function check(first: string, second: string) {
    assert.deepEqual(
      await links.evaluateAll((items) =>
        items.map((item) => item.getAttribute("href")),
      ),
      [new URL(first, target).href, new URL(second, target).href],
    )
  }

  await check("/first", "/second")
  await page.keyboard.press("Control+Home")
  const up = page.getByRole("button", { name: "Move block up" })
  const down = page.getByRole("button", { name: "Move block down" })
  assert.ok(await up.isDisabled())
  await down.focus()
  await page.keyboard.press("Enter")
  await page.getByText("Moved block to position 2 of 2.").waitFor()
  await check("/second", "/first")
  assert.ok(await down.isDisabled())
  await editor.focus()
  await page.keyboard.press("Control+z")
  await check("/first", "/second")
  await page.keyboard.press("Control+Shift+z")
  await check("/second", "/first")
  await page.keyboard.press("Control+End")
  await page
    .getByRole("button", { name: "Drag selected block" })
    .dragTo(links.first())
  await check("/first", "/second")
  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  await links.nth(1).waitFor()
  await check("/first", "/second")
  console.info(
    "Keyboard and drag order, boundaries, announcements, undo, redo and reload passed.",
  )
} finally {
  await browser.close()
}
