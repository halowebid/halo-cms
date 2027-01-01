import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "")

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.match(target.pathname, /^\/dashboard\/content\/[\w-]+\/create$/)

const source = [
  "# Local guide",
  "**sale**",
  "",
  "[Read more](https://example.org/guide)",
  "<button>Literal markup</button>",
  "[Unsupported](javascript:void(0))",
  "",
].join("\n")

const browser = await chromium.launch()

try {
  const page = await browser.newPage()
  await page.goto(target.href)
  const body = page.getByRole("textbox", { name: "Body" })
  await body.fill(source)
  const heading = page.getByRole("heading", { name: "Local guide" })
  await heading.waitFor()

  const strong = page.getByLabel("Markdown preview").locator("strong", {
    hasText: "sale",
  })

  assert.equal(await strong.count(), 1)

  const link = page.getByRole("link", { name: "Read more" })
  assert.equal(await link.getAttribute("href"), "https://example.org/guide")
  assert.equal(
    await page.getByRole("button", { name: "Literal markup" }).count(),
    0,
  )
  assert.equal(await page.getByRole("link", { name: "Unsupported" }).count(), 0)
  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  await heading.waitFor()
  assert.equal(await strong.count(), 1)
  assert.equal(await body.inputValue(), source)
  await page.screenshot({
    path: process.argv[3] ?? "/tmp/halo-markdown.png",
    fullPage: true,
  })
  console.info("Markdown source and preview survived reload.")
} finally {
  await browser.close()
}
