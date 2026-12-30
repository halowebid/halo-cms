import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { chromium } from "playwright"

const origin = "http://127.0.0.1:18080"

assert.equal(process.argv[2], "--disposable-fixture")

const password = readFileSync(0, "utf8").trim()

assert.match(password, /^[0-9a-f]{42}$/)

const browser = await chromium.launch()

try {
  const page = await browser.newPage({ baseURL: origin })
  page.setDefaultTimeout(10000)
  await page.route("**/*", (route) =>
    new URL(route.request().url()).origin === origin
      ? route.continue()
      : route.abort(),
  )
  await page.goto("/auth/login")
  await page.locator('[name="email"]').fill("fixture@example.test")
  await page.locator('[name="password"]').fill(password)
  await page.getByRole("button", { name: "Sign in" }).click()
  await page.waitForURL((url) => url.pathname !== "/auth/login")
  await page.goto("/account")
  await page.getByText("You are signed in.").waitFor()
  await page.getByRole("button", { name: "User menu" }).click()
  await page.getByRole("menuitem", { name: "Log out" }).click()
  await page.waitForURL("/signed-out")
  await page.goBack()
  await page.getByRole("button", { name: "Sign in" }).waitFor()
  assert.equal(new URL(page.url()).pathname, "/auth/login")
  assert.ok(!(await page.content()).includes("fixture@example.test"))
  await page.goto("/dashboard/forms/contact")
  await page.waitForURL("/auth/login")
  await page.screenshot({ path: "docs/m5-signed-out.png" })
  console.info("PASS: browser Back and direct inbox visit require sign-in")
} finally {
  await browser.close()
}
