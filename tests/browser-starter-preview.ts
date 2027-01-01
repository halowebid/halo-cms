import assert from "node:assert/strict"
import { chromium } from "playwright"

const target = new URL(process.argv[2] ?? "http://127.0.0.1:8000")

const artifact = process.argv[3] ?? "/tmp/halo-starter-preview.png"

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

const browser = await chromium.launch()

const page = await browser.newPage()

try {
  const createUrl = new URL("/dashboard/post-types/create", target).href

  for (const name of ["Blog post", "Shop product", "Review", "FAQ", "Event"]) {
    const button = page.getByRole("button", { name: `Preview ${name}` })
    await page.goto(createUrl)
    await button.waitFor()

    for (let step = 0; step < 80; step += 1) {
      await page.keyboard.press("Tab")

      if (
        await button.evaluate((element) => element === document.activeElement)
      ) {
        break
      }
    }

    assert.ok(
      await button.evaluate((element) => element === document.activeElement),
      name,
    )
    await page.keyboard.press("Enter")
    const preview = page.getByRole("region", { name: new RegExp(`^${name} ·`) })
    await preview.waitFor()
    await page.waitForFunction(
      () => document.activeElement?.id === "starter-preview-heading",
    )
    assert.ok(await preview.getByText("Singular name:").count())
    assert.ok(await preview.getByText("Plural name:").count())
    assert.ok(await preview.getByText("Post type key:").count())
    await page.keyboard.press("Tab")
    await page.keyboard.press("Tab")
    await page.keyboard.press("Enter")

    await page.waitForFunction(
      (buttonName) =>
        document.activeElement?.getAttribute("aria-label") === buttonName,
      `Preview ${name}`,
    )
    await page.keyboard.press("Enter")
    await page.waitForFunction(
      () => document.activeElement?.id === "starter-preview-heading",
    )
    await page.keyboard.press("Tab")
    await page.keyboard.press("Enter")
    await page.waitForFunction(() => document.activeElement?.id === "label")
    assert.equal(await page.getByLabel("Singular name").inputValue(), name)
  }

  await page.getByRole("button", { name: "Preview FAQ" }).focus()
  await page.keyboard.press("Enter")
  await page.waitForFunction(
    () => document.activeElement?.id === "starter-preview-heading",
  )
  await page.getByRole("button", { name: "Use this template" }).focus()
  await page.keyboard.press("Enter")
  const label = page.getByLabel("Singular name")
  await page.waitForFunction(() => document.activeElement?.id === "label")
  await label.fill("Edited FAQ")
  await page.getByRole("button", { name: "Preview Blog post" }).focus()
  await page.keyboard.press("Enter")
  await page.waitForFunction(
    () => document.activeElement?.id === "starter-preview-heading",
  )
  await page.getByRole("button", { name: "Use this template" }).focus()
  await page.keyboard.press("Enter")
  await page.getByRole("button", { name: "Keep editing" }).focus()
  await page.keyboard.press("Enter")
  assert.equal(await label.inputValue(), "Edited FAQ")
  await page.getByRole("button", { name: "Use this template" }).focus()
  await page.keyboard.press("Enter")
  await page.getByRole("button", { name: "Discard changes" }).focus()
  await page.keyboard.press("Enter")
  assert.equal(await page.getByLabel("Singular name").inputValue(), "Blog post")
  await page.screenshot({ path: artifact, fullPage: true })
  console.info(`Starter preview passed. Evidence: ${artifact}`)
} finally {
  await browser.close()
}
