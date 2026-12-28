import AxeBuilder from "@axe-core/playwright"
import assert from "node:assert/strict"
import { chromium, type Page } from "playwright"

async function scan(page: Page, state: string) {
  const { violations } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze()

  const findings = violations.map(({ id, help, nodes }) => ({
    id,
    help,
    elements: nodes.map(({ target, failureSummary }) => ({
      target,
      failureSummary,
    })),
  }))

  assert.equal(
    findings.length,
    0,
    `${state}: ${JSON.stringify(findings, null, 2)}`,
  )
  console.info(`${state}: no axe violations`)
}

async function install(page: Page, url: string, token: string) {
  await page.goto(`${url}/setup`)
  const prepare = page.getByRole("heading", { name: "Prepare the database" })
  await prepare.waitFor()
  await scan(page, "Database setup")

  const setupToken = page.getByLabel("Setup token", { exact: true })
  await setupToken.fill("wrong")
  await page.getByRole("button", { name: "Prepare database" }).click()
  await page
    .getByRole("alert")
    .filter({ hasText: "The setup token is not valid" })
    .waitFor()

  await setupToken.fill(token)
  await page.getByRole("button", { name: "Prepare database" }).click()
  await page.getByRole("heading", { name: "Choose authentication" }).waitFor()
  assert.equal(new URL(page.url()).pathname, "/setup")
  await scan(page, "Authentication setup")

  const mode = page.getByRole("combobox", { name: "Authentication method" })
  await mode.click()
  await page.getByRole("option", { name: "Laravel email and password" }).click()
  const adminEmail = page.getByLabel("New admin email")
  await adminEmail.waitFor()
  await mode.click()
  await page.getByRole("option", { name: "No authentication" }).click()
  await adminEmail.waitFor({ state: "hidden" })

  await setupToken.fill(token)
  await page.getByRole("button", { name: "Finish setup" }).click()
  await page.waitForURL(`${url}/`)
  assert.equal((await page.request.get(`${url}/setup`)).status(), 404)
  console.info("Fresh database installed from the browser")
}

const [url, trace, setupToken] = process.argv.slice(2)

assert.ok(
  url && trace,
  "Usage: node tests/accessibility.ts <url> <trace.zip> [disposable-setup-token]",
)

const browser = await chromium.launch()

try {
  const context = await browser.newContext({ colorScheme: "light" })
  await context.tracing.start({ screenshots: true, snapshots: true })

  try {
    const page = await context.newPage()

    if (setupToken) await install(page, url, setupToken)

    const response = await page.goto(url)
    assert.ok(response?.ok(), `Could not open ${url}`)

    const menu = page.getByRole("button", { name: "User menu", exact: true })
    await menu.waitFor()
    await scan(page, "Guest page")
    await menu.press("Enter")

    const appearance = page.getByRole("menuitem", { name: "Appearance" })
    await appearance.press("ArrowRight")

    for (const name of ["System", "Light", "Dark"]) {
      await page.getByRole("menuitemradio", { name, exact: true }).waitFor()
    }

    await scan(page, "Appearance menu")
    await page.keyboard.press("Escape")
    await page.keyboard.press("Escape")
    await menu.and(page.locator(":focus")).waitFor()
  } finally {
    await context.tracing.stop({ path: trace })
  }
} finally {
  await browser.close()
}
