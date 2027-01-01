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
  const blocks = page.getByRole("textbox", { name: "Blocks" })
  const keyboard = page.keyboard
  await page
    .getByRole("textbox", { name: "Title (required)" })
    .fill("Image drop")
  await blocks.click()
  await keyboard.type("Before")
  await keyboard.press("Enter")
  await keyboard.press("Enter")
  await keyboard.type("After")

  const transfer = await page.evaluateHandle(() => {
    const data = new DataTransfer()

    const bytes = Uint8Array.from(
      atob(
        "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
      ),
      (c) => c.charCodeAt(0),
    )

    for (const name of ["First.png", "Second.png"])
      data.items.add(new File([bytes], name, { type: "image/png" }))

    return data
  })

  const gate = Promise.withResolvers<void>()
  await page.route("**/dashboard/media/assets", async (route) => {
    await gate.promise
    await route.continue()
  })
  await blocks
    .locator("p")
    .nth(1)
    .dispatchEvent("drop", { dataTransfer: transfer })
  await page.getByText("Uploading images…").waitFor()
  await keyboard.type(" edited")
  gate.resolve()
  const images = blocks.locator("figure img")
  await images.nth(1).waitFor()
  await keyboard.type(" again")
  assert.deepEqual(
    await blocks
      .locator(":scope > *")
      .evaluateAll((nodes) =>
        nodes.map((n) => n.querySelector("img")?.alt ?? n.textContent),
      ),
    ["Before", "First.png", "Second.png", "After edited again"],
  )
  await blocks
    .locator("p")
    .last()
    .dispatchEvent("drop", { dataTransfer: transfer })
  await images.nth(3).waitFor()
  assert.equal(
    await blocks.locator("p").last().innerText(),
    "After edited again",
  )
  assert.equal(
    await blocks
      .locator(":scope > p:last-of-type + figure + figure img")
      .getAttribute("alt"),
    "Second.png",
  )
  await page.route("**/dashboard/media/assets", (route) =>
    route.fulfill({ status: 422 }),
  )
  await blocks
    .locator("p")
    .first()
    .dispatchEvent("drop", { dataTransfer: transfer })
  await page
    .getByRole("alert")
    .filter({ hasText: "Could not insert" })
    .waitFor()
  assert.equal(await images.count(), 4)
  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()
  await images.nth(3).waitFor()
  assert.equal(
    await blocks.locator("p").last().innerText(),
    "After edited again",
  )
  console.info("Delayed drop, order, caret, upload failure and reload passed.")
} finally {
  await browser.close()
}
