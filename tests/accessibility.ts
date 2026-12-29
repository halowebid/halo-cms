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
  await page.getByRole("heading", { name: "Set up your site" }).waitFor()
  await scan(page, "Site settings")
  await page.getByLabel("Site name").fill("Studio CMS")
  await page.getByRole("button", { name: "Continue to authentication" }).click()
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
  await page.getByRole("heading", { name: "Setup complete" }).waitFor()
  await scan(page, "Setup complete")
  const viewport = page.viewportSize()
  await page.setViewportSize({ width: 320, height: 700 })
  await page.getByRole("link", { name: "Open dashboard" }).click()
  await page.getByRole("heading", { name: "Overview", exact: true }).waitFor()
  await page.getByText("Studio CMS", { exact: true }).waitFor()
  assert.ok(
    await page.evaluate(() => document.documentElement.scrollWidth <= 320),
    "The dashboard must not scroll horizontally at 320 CSS pixels",
  )
  const openNav = page.getByRole("button", { name: "Open navigation" })
  await openNav.click()
  const navigation = page.getByRole("navigation", { name: "CMS workspace" })
  const settings = navigation.getByRole("link", { name: "Settings" })
  await settings.waitFor()
  await page.waitForFunction(() => {
    const dialog = document.querySelector("[role='dialog']")

    return Boolean(dialog && getComputedStyle(dialog).opacity === "1")
  })
  await scan(page, "Mobile navigation drawer")
  await settings.press("Enter")
  await page.getByRole("heading", { name: "Settings", exact: true }).waitFor()
  await openNav.click()
  await settings.waitFor()
  assert.equal(await settings.getAttribute("aria-current"), "page")
  const users = navigation.getByRole("link", { name: "Users" })
  await users.press("Enter")
  await page.getByRole("heading", { name: "Users", exact: true }).waitFor()
  await openNav.click()
  await users.waitFor()
  assert.equal(await users.getAttribute("aria-current"), "page")
  assert.equal(await settings.getAttribute("aria-current"), null)
  await page.keyboard.press("Escape")
  await page.getByRole("dialog").waitFor({ state: "hidden" })
  await scan(page, "Users dashboard shell")

  if (viewport) await page.setViewportSize(viewport)
  const installed = await page.goto(`${url}/setup`)
  assert.equal(installed?.status(), 200)
  assert.equal(page.url(), `${url}/dashboard`)
  await page.getByRole("heading", { name: "Overview", exact: true }).waitFor()
  await page.goto(url)
  await page.waitForURL(`${url}/`)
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
