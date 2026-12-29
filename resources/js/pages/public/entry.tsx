import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { RenderedDocument, SiteMenu, Term } from "@/types/content"

import { RenderedDocumentView } from "@/components/rendered-document"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { PublicSiteLayout } from "@/layouts/public-site"
import { tokens } from "@/styles/tokens.stylex"

export function PublicEntryPage({
  document,
  terms,
  headerMenu,
  footerMenu,
  canonicalUrl,
}: {
  document: RenderedDocument
  terms?: Term[]
  headerMenu?: SiteMenu | null
  footerMenu?: SiteMenu | null
  canonicalUrl?: string
}) {
  const collectionHref = `/content/${document.typeKey}`

  return (
    <PublicSiteLayout
      title={document.title || "Untitled"}
      description={document.description}
      canonicalUrl={canonicalUrl}
      headerMenu={headerMenu}
      footerMenu={footerMenu}
    >
      <Box render={<div {...stylex.props(styles.wrap)} />}>
        <Stack>
          <Box>
            <Button
              size="sm"
              variant="outline"
              render={<Link href={collectionHref} />}
            >
              All {document.typePlural}
            </Button>
          </Box>
          <RenderedDocumentView doc={document} />
          {terms && terms.length > 0 && (
            <HStack>
              {terms.map((term) => (
                <Badge key={term.id} variant="secondary">
                  {term.name}
                </Badge>
              ))}
            </HStack>
          )}
        </Stack>
      </Box>
    </PublicSiteLayout>
  )
}

const styles = stylex.create({
  wrap: {
    maxInlineSize: "48rem",
    marginInline: "auto",
    display: "flex",
    flexDirection: "column",
    gap: `calc(${tokens["--spacing"]} * 4)`,
  },
})

export { PublicEntryPage as default }
