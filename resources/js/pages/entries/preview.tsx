import { Link } from "@inertiajs/react"

import type { RenderedDocument } from "@/types/content"

import { RenderedDocumentView } from "@/components/rendered-document"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Workspace } from "@/layouts/workspace"

export function EntryPreviewPage({ document }: { document: RenderedDocument }) {
  const editHref = document.locale
    ? `/dashboard/content/${document.typeId}/${document.documentId}/edit?locale=${encodeURIComponent(document.locale)}`
    : `/dashboard/content/${document.typeId}/${document.documentId}/edit`

  return (
    <Workspace title={`Preview: ${document.title || "Untitled"}`}>
      <Stack>
        <HStack>
          <Button size="sm" variant="outline" render={<Link href={editHref} />}>
            Back to editor
          </Button>
        </HStack>
        <RenderedDocumentView doc={document} />
      </Stack>
    </Workspace>
  )
}

export { EntryPreviewPage as default }
