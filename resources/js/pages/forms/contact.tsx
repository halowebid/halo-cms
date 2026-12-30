import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { ContactRevision } from "@/types/content"

import {
  InstallationField,
  focusInvalidInstallationField,
} from "@/components/installation-layout"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"

interface ReceivedInquiry extends ContactRevision {
  id: string
  email: string
  message: string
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
                <Text tone="muted">Form version {item.version}</Text>
                <Text>
                  {item.emailLabel}: {item.email}
                </Text>
                <Text>
                  {item.messageLabel}: {item.message}
                </Text>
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

export { ContactInbox as default }

const styles = stylex.create({
  inquiry: { overflowWrap: "anywhere", whiteSpace: "pre-wrap" },
})
