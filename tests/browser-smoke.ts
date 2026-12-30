import assert from "node:assert/strict"
import {
  createServer,
  type IncomingMessage,
  type ServerResponse,
} from "node:http"
import { chromium, type Page } from "playwright"

const target = new URL(process.argv[2] ?? "http://127.0.0.1:8000")

const report = process.argv[3] ?? "/tmp/halo-cms-browser-smoke.zip"

assert.ok(["localhost", "127.0.0.1"].includes(target.hostname))

assert.equal(target.protocol, "http:")

let version = 1

async function proxy(request: IncomingMessage, response: ServerResponse) {
  try {
    const path = request.url ?? ""
    assert.ok(path.startsWith("/"))

    const url = new URL(path, target)
    assert.equal(url.origin, target.origin)
    assert.ok(request.method === "GET" || request.method === "HEAD")

    const forwarded = new Headers()

    for (const [name, value] of Object.entries(request.headers)) {
      if (
        value &&
        (name === "accept" || name === "cookie" || name.startsWith("x-inertia"))
      ) {
        forwarded.set(name, [value].flat().join(", "))
      }
    }

    const upstream = await fetch(url, {
      method: request.method,
      headers: forwarded,
      redirect: "manual",
    })

    const headers = new Headers(upstream.headers)
    headers.delete("content-encoding")
    headers.delete("content-length")

    const location = headers.get("location") ?? ""

    if (location.startsWith(`${target.origin}/`)) {
      headers.set("location", location.slice(target.origin.length))
    }

    const worker = url.pathname === "/sw.js" && upstream.ok

    if (worker) {
      headers.delete("etag")
      headers.delete("last-modified")
      headers.set("cache-control", "no-store")
    }

    const body = Buffer.from(await upstream.arrayBuffer())
    response.writeHead(upstream.status, Object.fromEntries(headers))

    if (worker) {
      response.write(body)
      response.end(`\nself.addEventListener("message", (event) => {
        if (event.data === "smoke-version") event.ports[0].postMessage(${version});
      });\n`)
    } else {
      response.end(body)
    }
  } catch (error) {
    response.writeHead(502).end(String(error))
  }
}

const server = createServer((request, response) => {
  void proxy(request, response)
})

await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve))

async function waitForActiveWorker(page: Page) {
  await page.evaluate(async () => {
    const { active } = await navigator.serviceWorker.ready

    if (!active || active.state === "activated") return

    await new Promise<void>((resolve, reject) => {
      const timeout = setTimeout(
        () => reject(new Error("Worker did not activate")),
        15_000,
      )

      active.addEventListener("statechange", () => {
        if (active.state !== "activated") return

        clearTimeout(timeout)
        resolve()
      })
    })
  })
}

async function expectWorkerVersion(page: Page, expected: number) {
  await page.waitForFunction(() => Boolean(navigator.serviceWorker.controller))

  const observed = await page.evaluate(async () => {
    const channel = new MessageChannel()

    const response = new Promise<unknown>((resolve, reject) => {
      const timeout = setTimeout(
        () => reject(new Error("Worker did not answer")),
        15_000,
      )

      channel.port1.onmessage = (event: MessageEvent<unknown>) => {
        clearTimeout(timeout)
        channel.port1.close()
        resolve(event.data)
      }
    })

    navigator.serviceWorker.controller?.postMessage("smoke-version", [
      channel.port2,
    ])

    return await response
  })

  assert.equal(observed, expected)
}

async function smoke() {
  const browser = await chromium.launch()

  try {
    const context = await browser.newContext()
    await context.tracing.start({ screenshots: true, snapshots: true })

    try {
      await context.addInitScript(() => {
        if (location.protocol !== "http:") return

        const visits = Number(sessionStorage.getItem("smoke-visits") ?? "0")
        sessionStorage.setItem("smoke-visits", String(visits + 1))
      })
      const page = await context.newPage()
      const hydrationErrors: string[] = []

      const hydrationPattern =
        /hydrat|server.rendered|react error #(418|423|425)/i

      page.on("console", (message) => {
        if (
          ["warning", "error"].includes(message.type()) &&
          hydrationPattern.test(message.text())
        ) {
          hydrationErrors.push(message.text())
        }
      })
      page.on("pageerror", (error) => {
        if (hydrationPattern.test(error.message)) {
          hydrationErrors.push(error.message)
        }
      })
      const address = server.address()
      assert.ok(address instanceof Object)
      const { port } = address
      const origin = `http://127.0.0.1:${port}`

      const staticContext = await browser.newContext({
        javaScriptEnabled: false,
      })

      try {
        const staticPage = await staticContext.newPage()
        assert.equal((await staticPage.goto(origin))?.status(), 200)
        assert.equal(
          await staticPage
            .getByRole("heading", { name: "halo-cms", exact: true })
            .isVisible(),
          true,
        )
        assert.equal(
          await staticPage
            .getByText("Let's get started.", { exact: true })
            .isVisible(),
          true,
        )
      } finally {
        await staticContext.close()
      }

      const updateDialog = page.getByRole("dialog", {
        name: "Update available",
      })

      const later = updateDialog.getByRole("button", { name: "Not now" })
      const reload = updateDialog.getByRole("button", { name: "Reload now" })

      assert.equal((await page.goto(origin))?.status(), 200)
      await page
        .getByRole("heading", { name: "halo-cms", exact: true })
        .waitFor()
      assert.equal(await page.title(), "halo-cms")

      const manifestResponse = await context.request.get(
        `${origin}/site.webmanifest`,
      )

      assert.ok(manifestResponse.ok())
      assert.partialDeepStrictEqual(await manifestResponse.json(), {
        name: "halo-cms",
        short_name: "halo-cms",
      })

      const trigger = page.getByRole("button", {
        name: "User menu",
        exact: true,
      })

      await trigger.click()
      await page.getByRole("menuitem", { name: "Appearance" }).waitFor()
      assert.equal(
        await page.getByRole("menuitem", { name: "Account details" }).count(),
        0,
      )
      assert.equal(
        await page.getByRole("menuitem", { name: "Log out" }).count(),
        0,
      )
      await page
        .getByRole("menuitem", { name: "Appearance" })
        .press("ArrowRight")

      for (const name of ["System", "Light", "Dark"]) {
        await page.getByRole("menuitemradio", { name, exact: true }).waitFor()
      }

      await page.keyboard.press("Escape")
      await page.keyboard.press("Escape")

      await waitForActiveWorker(page)

      if (
        !(await page.evaluate(() =>
          Boolean(navigator.serviceWorker.controller),
        ))
      ) {
        await page.reload()
      }

      await expectWorkerVersion(page, 1)
      assert.equal(await updateDialog.count(), 0)

      const oldCache = `workbox-precache-v1-${origin}/`
      const unrelatedCache = "smoke-unrelated-cache"
      await page.evaluate(
        async ({ oldCache, unrelatedCache }) => {
          const cache = await caches.open(oldCache)
          await cache.put("/smoke-obsolete", new Response("obsolete"))
          await caches.open(unrelatedCache)
        },
        { oldCache, unrelatedCache },
      )
      assert.ok(await page.evaluate((name) => caches.has(name), oldCache))

      const beforeDismiss = await page.evaluate(() =>
        Number(sessionStorage.getItem("smoke-visits")),
      )

      version = 2
      await page.evaluate(async () =>
        (await navigator.serviceWorker.ready).update(),
      )
      await later.waitFor()
      assert.ok(
        await later.evaluate((button) => button === document.activeElement),
      )
      await later.click()
      await updateDialog.waitFor({ state: "hidden" })
      await expectWorkerVersion(page, 1)
      assert.equal(
        await page.evaluate(() =>
          Number(sessionStorage.getItem("smoke-visits")),
        ),
        beforeDismiss,
      )

      await page.reload()
      await reload.waitFor()

      const visits = await page.evaluate(() =>
        Number(sessionStorage.getItem("smoke-visits")),
      )

      await Promise.all([page.waitForEvent("load"), reload.click()])
      await expectWorkerVersion(page, 2)
      await trigger.waitFor()
      assert.equal(
        await page.evaluate(() =>
          Number(sessionStorage.getItem("smoke-visits")),
        ),
        visits + 1,
      )
      assert.equal(await updateDialog.count(), 0)
      assert.equal(
        await page.evaluate((name) => caches.has(name), oldCache),
        false,
      )
      assert.ok(await page.evaluate((name) => caches.has(name), unrelatedCache))
      await context.setOffline(true)
      await page.goto(origin)
      await page.getByRole("heading", { name: /offline/i }).waitFor()
      assert.deepEqual(hydrationErrors, [], "Hydration warnings or errors")
      console.info(
        "Guest menu, update dismissal, single reload, and offline fallback passed",
      )
    } finally {
      await context.tracing.stop({ path: report })
      console.info(`Browser trace: ${report}`)
    }
  } finally {
    await browser.close()
  }
}

try {
  await smoke()
} finally {
  server.closeAllConnections()
  server.close()
}
