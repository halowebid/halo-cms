import { customAlphabet } from "nanoid"
import { useRef, useState, type ChangeEvent, type FormEvent } from "react"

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
  const [answer, setAnswer] = useState("")

  const showEmail =
    !revision.emailWhenMessage || answer === revision.emailWhenMessage

  const changeAnswer = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) =>
      setAnswer(event.currentTarget.value),
  )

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
      setAnswer("")
      key.current = ""
      setStatus("Your message was received.")
    } else if (result === 409) {
      setStatus(
        "This form or message changed. Copy your message and reload before sending again.",
      )
    } else if (result === 413) {
      setStatus("Select a PNG image no larger than 128 KiB.")
    } else if (result === 422) {
      setStatus("Check the required fields and any attached image.")
    } else {
      setStatus("Receipt not confirmed. Retry without changing your message.")
    }

    busy.current = false
    setSending(false)
  })

  return (
    <form method="post" action="/forms/contact/inquiries" onSubmit={submit}>
      <Stack>
        {revision.emailWhenMessage && (
          <>
            <Label htmlFor="answer">{revision.messageLabel}</Label>
            <Input
              id="answer"
              name="message"
              value={answer}
              onChange={changeAnswer}
              required
              maxLength={4000}
              readOnly={sending}
            />
          </>
        )}
        {showEmail && (
          <>
            {" "}
            <Label htmlFor="email">
              {revision.emailLabel}
              {revision.emailOptional ? " (optional)" : ""}
            </Label>
            <Input
              id="email"
              type="email"
              name="email"
              autoComplete="email"
              maxLength={254}
              required={!revision.emailOptional}
              readOnly={sending}
            />
          </>
        )}
        {!revision.emailWhenMessage && (
          <>
            {" "}
            <Label htmlFor="message">
              {revision.messageLabel}
              {revision.messageOptional ? " (optional)" : ""}
            </Label>
            <Textarea
              id="message"
              name="message"
              rows={6}
              maxLength={4000}
              required={!revision.messageOptional}
              readOnly={sending}
            />
          </>
        )}
        {revision.attachments === "png" && (
          <>
            <Label htmlFor="attachment">
              Private PNG (optional, up to 128 KiB and 2048 × 2048 pixels)
            </Label>
            <Input
              id="attachment"
              type="file"
              name="attachment"
              accept="image/png"
              disabled={sending}
            />
          </>
        )}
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
    const file = values.get("attachment")
    let attachment: string | undefined

    if (file instanceof File && file.name) {
      if (
        file.size === 0 ||
        file.size > 128 * 1024 ||
        file.type !== "image/png"
      )
        return 413

      const bytes = new Uint8Array(await file.arrayBuffer())
      let binary = ""

      for (const byte of bytes) binary += String.fromCharCode(byte)

      attachment = btoa(binary)
    }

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
        attachment,
        key,
        email: values.get("email") ?? undefined,
        message: values.get("message"),
      }),
    })

    return response.status
  } catch {
    return 0
  }
}

export { ContactPage as default }
