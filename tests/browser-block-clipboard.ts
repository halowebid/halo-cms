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
    .fill("Clipboard")
  await editor.click()
  await page.evaluate(() =>
    navigator.clipboard.write([
      new ClipboardItem({
        "text/html": new Blob(
          [
            '<p><b>Bold</b> <i>Italic</i> <a href="/guide">Guide</a><script>window.clipboardTest=true</script></p>',
          ],
          { type: "text/html" },
        ),
      }),
    ]),
  )
  await page.keyboard.press("Control+v")
  await editor.locator("a").waitFor()
  assert.equal(await editor.innerText(), "Bold Italic Guide")
  assert.equal(await editor.locator("script").count(), 0)
  await page.keyboard.press("Control+End")
  await page.keyboard.press("Enter")
  const text = "日本語 café 👋\nمرحبا"
  await page.evaluate((value) => navigator.clipboard.writeText(value), text)
  await page.keyboard.press("Control+v")
  await editor.getByText("مرحبا").waitFor()
  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  await editor.getByText("مرحبا").waitFor()
  assert.equal(await editor.locator("strong").innerText(), "Bold")
  assert.equal(await editor.locator("em").innerText(), "Italic")
  assert.equal(
    await editor.locator("a").getAttribute("href"),
    new URL("/guide", target).href,
  )
  assert.ok((await editor.innerText()).includes("日本語 café 👋"))
  assert.equal(await editor.locator("script").count(), 0)
  console.info(
    "Formatted and plain clipboard input, mixed scripts and marks survived reload.",
  )
} finally {
  await browser.close()
}
