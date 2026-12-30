import type { FormEvent } from "react"

import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { ContactRevision } from "@/types/content"

import {
  InstallationField,
  focusInvalidInstallationField,
} from "@/components/installation-layout"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { Workspace } from "@/layouts/workspace"
import { xsrfToken } from "@/lib/autosave"

interface ReceivedInquiry extends Pick<
  ContactRevision,
  "version" | "emailLabel" | "messageLabel"
> {
  id: string
  email: string
  message: string
  hasAttachment: boolean
  status: keyof typeof statuses
  canExpire: boolean
}

export function ContactInbox({
  revision,
  inquiries,
  page,
  hasMore,
}: {
  revision: ContactRevision
  inquiries: ReceivedInquiry[] | null
  page: number
  hasMore: boolean
}) {
  return (
    <Workspace title="Contact form">
      <Stack>
        {revision.version > 0 ? (
          <Link href="/contact">
            View published form (version {revision.version})
          </Link>
        ) : (
          <Text>Publish to accept private inquiries at /contact.</Text>
        )}
        <Form
          key={revision.version}
          action="/dashboard/forms/contact/revisions"
          method="post"
          onError={focusInvalidInstallationField}
        >
          {({ processing, errors }) => (
            <Stack>
              <InstallationField
                label="Email field label"
                name="emailLabel"
                defaultValue={revision.emailLabel || "Email address"}
                maxLength={100}
                required
                error={errors.emailLabel}
              />
              <InstallationField
                label="Message field label"
                name="messageLabel"
                defaultValue={revision.messageLabel || "Message"}
                maxLength={100}
                required
                error={errors.messageLabel}
              />
              {revision.emailWhenMessage && (
                <Text>
                  Show the email field only when the answer is “
                  {revision.emailWhenMessage}”.
                </Text>
              )}
              <Label htmlFor="attachments">
                <Checkbox
                  id="attachments"
                  name="attachments"
                  value="png"
                  defaultChecked={revision.attachments === "png"}
                />{" "}
                Allow one private PNG image per inquiry (128 KiB maximum)
              </Label>
              <Label htmlFor="wordpressPreview">
                Reviewed WordPress form preview (optional)
              </Label>
              <Text id="preview-help" tone="muted">
                Paste one object from form_previews to replace the field rules.
                Leave blank to keep them. Review delivery settings separately.
                No recipients are imported.
              </Text>
              <Textarea
                id="wordpressPreview"
                name="wordpressPreview"
                rows={4}
                maxLength={8192}
                aria-invalid={Boolean(errors.wordpressPreview)}
                aria-describedby={
                  errors.wordpressPreview
                    ? "preview-help preview-error"
                    : "preview-help"
                }
              />
              {errors.wordpressPreview && (
                <Text role="alert" id="preview-error">
                  {errors.wordpressPreview}
                </Text>
              )}
              <Button type="submit" disabled={processing}>
                Publish contact form
              </Button>
            </Stack>
          )}
        </Form>
        <Heading render={<h2>Private inquiries</h2>} />
        {inquiries?.length ? (
          inquiries.map((item) => (
            <Box
              key={item.id}
              render={<article {...stylex.props(styles.inquiry)} />}
            >
              <Stack>
                <Text tone="muted">
                  Form version {item.version} · {statuses[item.status]}
                </Text>
                <Text>
                  {item.emailLabel}: {item.email}
                </Text>
                <Text>
                  {item.messageLabel}: {item.message}
                </Text>
                {item.hasAttachment && (
                  <Button
                    variant="outline"
                    render={
                      <a
                        href={`/dashboard/forms/contact/inquiries/${item.id}/attachment`}
                        download
                      >
                        Download private PNG
                      </a>
                    }
                  />
                )}
                <InquiryActions item={item} />
              </Stack>
            </Box>
          ))
        ) : (
          <Text>No inquiries on this page.</Text>
        )}
        {page > 1 && (
          <Link href={`/dashboard/forms/contact?page=${page - 1}`}>
            Newer inquiries
          </Link>
        )}
        {hasMore && (
          <Link href={`/dashboard/forms/contact?page=${page + 1}`}>
            Older inquiries
          </Link>
        )}
      </Stack>
    </Workspace>
  )
}

function prepareExport(event: FormEvent<HTMLFormElement>) {
  const token = event.currentTarget.elements.namedItem("_token")

  if (token instanceof HTMLInputElement) token.value = xsrfToken()
}

const reviewOptions = { preserveScroll: true }

const statuses = {
  new: "New",
  assigned: "Assigned",
  resolved: "Resolved",
  spam: "Spam",
  in_trash: "Trash",
}

export function InquiryActions({ item }: { item: ReceivedInquiry }) {
  const path = `/dashboard/forms/contact/inquiries/${item.id}`
  const confirmId = `confirm-${item.id}`

  return (
    <Stack>
      <form
        method="post"
        action={`${path}/export.json`}
        onSubmit={prepareExport}
      >
        <input type="hidden" name="_token" />
        <Button type="submit" variant="outline">
          Export inquiry as JSON
        </Button>
      </form>
      <Box render={<div {...stylex.props(styles.actions)} />}>
        {Object.entries(statuses).map(
          ([status, label]) =>
            status !== item.status &&
            (item.status !== "in_trash" || status === "new") && (
              <Form
                key={status}
                method="post"
                action={`${path}/status`}
                options={reviewOptions}
              >
                {({ processing }) => (
                  <>
                    <input type="hidden" name="status" value={status} />
                    <Button
                      variant="outline"
                      type="submit"
                      disabled={processing}
                    >
                      {item.status === "in_trash"
                        ? "Restore"
                        : `Move to ${label}`}
                    </Button>
                  </>
                )}
              </Form>
            ),
        )}
      </Box>
      {item.status === "in_trash" && !item.canExpire && (
        <Text tone="muted">
          Permanent deletion becomes available after 30 days in trash.
        </Text>
      )}
      {item.canExpire && (
        <Form method="post" action={`${path}/expiry`}>
          {({ processing, errors }) => (
            <Stack>
              <Label htmlFor={confirmId}>
                Type delete to permanently remove this inquiry. This cannot be
                undone.
              </Label>
              <Input
                id={confirmId}
                name="confirm"
                required
                pattern="delete"
                autoComplete="off"
                aria-invalid={Boolean(errors.confirm)}
                aria-describedby={
                  errors.confirm ? `${confirmId}-error` : undefined
                }
              />
              {errors.confirm && (
                <Text role="alert" id={`${confirmId}-error`}>
                  {errors.confirm}
                </Text>
              )}
              <Button type="submit" variant="destructive" disabled={processing}>
                Delete permanently
              </Button>
            </Stack>
          )}
        </Form>
      )}
    </Stack>
  )
}

export { ContactInbox as default }

const styles = stylex.create({
  actions: { display: "flex", flexWrap: "wrap", gap: 8 },
  inquiry: { overflowWrap: "anywhere", whiteSpace: "pre-wrap" },
})
