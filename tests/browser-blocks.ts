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
  const menu = page.getByRole("list", { name: "Slash insert commands" })
  const keyboard = page.keyboard
  await page
    .getByRole("textbox", { name: "Title (required)" })
    .fill("Block check")
  await blocks.click()
  const asset = process.argv[3]

  if (asset) {
    await page
      .getByRole("button", { name: "Insert image from media library" })
      .click()
    await page.getByText(asset, { exact: true }).click()
    await page.getByRole("button", { name: "Insert selected images" }).click()
    await blocks.getByRole("img").waitFor()
    await blocks.focus()
    await keyboard.press("Control+a")
    await keyboard.press("Backspace")
    await blocks.locator("p").waitFor()
    assert.equal(await blocks.getByRole("img").count(), 0)
    assert.equal(await blocks.innerText().then((text) => text.trim()), "")
  }

  await keyboard.type("inline /h2")
  assert.equal(await menu.count(), 0)
  await keyboard.press("Control+a")
  await keyboard.press("Backspace")
  await blocks.locator("p").waitFor()
  await keyboard.type("/h2")
  await menu.waitFor()
  await keyboard.press("Enter")
  await blocks.locator("h2").waitFor()
  await keyboard.type("abcd")
  await keyboard.press("Shift+ArrowLeft")
  await keyboard.press("Shift+ArrowLeft")
  await keyboard.press("Control+b")
  assert.equal(await blocks.locator("strong").innerText(), "cd")
  await page.getByRole("combobox", { name: "Text style" }).click()
  await page.getByRole("option", { name: "Paragraph", exact: true }).click()
  await blocks.locator("p strong").waitFor()
  assert.equal(await blocks.innerText(), "abcd")
  assert.equal(await blocks.locator("h2").count(), 0)
  await blocks.focus()
  await keyboard.press("End")
  await keyboard.press("ArrowLeft")
  await keyboard.press("Enter")
  assert.deepEqual(await blocks.locator("p").allTextContents(), ["abc", "d"])
  assert.deepEqual(await blocks.locator("strong").allTextContents(), ["c", "d"])
  await keyboard.press("Backspace")
  assert.equal(await blocks.innerText(), "abcd")
  await keyboard.press("Home")
  await keyboard.press("ArrowRight")
  await keyboard.press("Shift+ArrowRight")
  await keyboard.press("Shift+ArrowRight")
  await keyboard.press("Control+i")
  assert.equal(
    (await blocks.locator(".halo-rt-text-italic").allTextContents()).join(""),
    "bc",
  )
  await keyboard.press("ArrowRight")
  await keyboard.press("Shift+ArrowLeft")
  await keyboard.press("Control+b")
  assert.equal((await blocks.locator("strong").allTextContents()).join(""), "d")
  await keyboard.press("End")
  await keyboard.press("Shift+Enter")
  await keyboard.type("next")
  const secondAsset = process.argv[4]

  if (asset && secondAsset) {
    const picker = page.getByRole("button", {
      name: "Insert image from media library",
    })

    await picker.click()
    await page.getByText(secondAsset, { exact: true }).click()
    await page.getByText(asset, { exact: true }).click()
    await page.getByRole("button", { name: "Insert selected images" }).click()
    await picker.click()
    await page.getByText(asset, { exact: true }).click()
    await page.getByRole("button", { name: "Cancel", exact: true }).click()
    assert.equal(await blocks.getByRole("img").count(), 2)
  }

  await page.getByRole("button", { name: "Save draft" }).click()
  await page.waitForURL(/\/edit(?:\?|$)/)
  await page.reload()

  if (asset && secondAsset) {
    const images = blocks.getByRole("img")
    assert.equal(await images.nth(0).getAttribute("alt"), "Green portrait")
    assert.equal(await images.nth(1).getAttribute("alt"), "Blue rectangle")
    assert.equal(
      await blocks.locator("figcaption").innerText(),
      "Portrait caption",
    )
    assert.equal(await images.count(), 2)
  } else assert.equal(await blocks.innerText(), "abcd\nnext")
  assert.equal(await blocks.locator("h2").count(), 0)
  console.info(
    "Blocks heading, marks, split, join and soft break survived editing and reload.",
  )
} finally {
  await browser.close()
}
