import { Form, Link } from "@inertiajs/react"

import type { RenderedDocument } from "@/types/content"

import { RenderedDocumentView } from "@/components/rendered-document"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"

interface EntryPreviewProps {
  document: RenderedDocument | null
  previewError?: string
  editPath?: string
}

export function EntryPreviewPage({
  document,
  previewError,
  editPath,
}: EntryPreviewProps) {
  if (!document) {
    return (
      <Workspace title="Preview unavailable">
        <Stack>
          <Text tone="muted">
            {previewError ??
              "This preview route is unavailable. Return to the editor to refresh."}
          </Text>
          {editPath ? (
            <HStack>
              <Button
                size="sm"
                variant="outline"
                render={<Link href={editPath} />}
              >
                Back to editor
              </Button>
            </HStack>
          ) : null}
        </Stack>
      </Workspace>
    )
  }

  const resolvedEditHref =
    editPath ??
    (document.locale
      ? `/dashboard/content/${document.typeId}/${document.documentId}/edit?locale=${encodeURIComponent(document.locale)}`
      : `/dashboard/content/${document.typeId}/${document.documentId}/edit`)

  const closeHref = document.locale
    ? `/dashboard/content/${document.typeId}/${document.documentId}/preview/close?locale=${encodeURIComponent(document.locale)}`
    : `/dashboard/content/${document.typeId}/${document.documentId}/preview/close`

  return (
    <Workspace title={`Preview: ${document.title || "Untitled"}`}>
      <Stack>
        <HStack>
          <Button
            size="sm"
            variant="outline"
            render={<Link href={resolvedEditHref} />}
          >
            Back to editor
          </Button>
          <Form action={closeHref} method="post">
            <Button size="sm" variant="outline" type="submit">
              Close preview
            </Button>
          </Form>
        </HStack>
        <RenderedDocumentView doc={document} />
      </Stack>
    </Workspace>
  )
}

export { EntryPreviewPage as default }
