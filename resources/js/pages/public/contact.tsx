import { customAlphabet } from "nanoid"
import { useRef, useState, type FormEvent } from "react"

import type { ContactRevision, SiteMenu } from "@/types/content"

import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Textarea } from "@/components/ui/textarea"
import { useEventCallback } from "@/hooks/use-event-callback"
import { PublicSiteLayout } from "@/layouts/public-site"
import { xsrfToken } from "@/lib/autosave"

const newKey = customAlphabet("0123456789abcdef", 32)

export function ContactPage({
  revision,
  ...layout
}: {
  revision: ContactRevision
  canonicalUrl: string
  headerMenu: SiteMenu | null
  footerMenu: SiteMenu | null
}) {
  return (
    <PublicSiteLayout
      {...layout}
      title="Contact"
      description="Send a private message to the site administrator."
    >
      <Stack>
        <Heading
          render={
            <h1 id="page-heading" tabIndex={-1}>
              Contact
            </h1>
          }
        />
        <ContactForm key={revision.version} revision={revision} />
      </Stack>
    </PublicSiteLayout>
  )
}

export function ContactForm({ revision }: { revision: ContactRevision }) {
  const key = useRef("")
  const [status, setStatus] = useState("")
  const [sending, setSending] = useState(false)
  const busy = useRef(false)

  const submit = useEventCallback(async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()

    if (busy.current) return

    const form = event.currentTarget
    const values = new FormData(form)

    if (!key.current) key.current = newKey()

    busy.current = true
    setSending(true)
    setStatus("Sending…")

    const result = await sendInquiry(values, revision.version, key.current)

    if (result === 204) {
      form.reset()
      key.current = ""
      setStatus("Your message was received.")
    } else if (result === 409) {
      setStatus(
        "This form or message changed. Copy your message and reload before sending again.",
      )
    } else if (result === 422) {
      setStatus("Check your email and enter a message.")
    } else {
      setStatus("Receipt not confirmed. Retry without changing your message.")
    }

    busy.current = false
    setSending(false)
  })

  return (
    <form method="post" action="/forms/contact/inquiries" onSubmit={submit}>
      <Stack>
        <Label htmlFor="email">{revision.emailLabel}</Label>
        <Input
          id="email"
          type="email"
          name="email"
          autoComplete="email"
          maxLength={254}
          required
          readOnly={sending}
        />
        <Label htmlFor="message">{revision.messageLabel}</Label>
        <Textarea
          id="message"
          name="message"
          rows={6}
          maxLength={4000}
          required
          readOnly={sending}
        />
        <Button type="submit" disabled={sending}>
          Send message
        </Button>
        <output>{status}</output>
      </Stack>
    </form>
  )
}

async function sendInquiry(values: FormData, version: number, key: string) {
  try {
    const response = await fetch("/forms/contact/inquiries", {
      method: "POST",
      redirect: "error",
      headers: {
        "Content-Type": "application/json",
        Accept: "application/json",
        "X-XSRF-TOKEN": xsrfToken(),
      },
      body: JSON.stringify({
        version,
        key,
        email: values.get("email"),
        message: values.get("message"),
      }),
    })

    return response.status
  } catch {
    return 0
  }
}

export { ContactPage as default }
