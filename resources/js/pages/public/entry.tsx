import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { RenderedDocument, SiteMenu } from "@/types/content"

import { RenderedDocumentView } from "@/components/rendered-document"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Stack } from "@/components/ui/stack"
import { PublicSiteLayout } from "@/layouts/public-site"
import { tokens } from "@/styles/tokens.stylex"

export function PublicEntryPage({
  document,
  headerMenu,
  footerMenu,
  canonicalUrl,
  alternates,
}: {
  document: RenderedDocument
  headerMenu?: SiteMenu | null
  footerMenu?: SiteMenu | null
  canonicalUrl?: string
  alternates?: { locale: string; url: string }[]
}) {
  const collectionHref = `/content/${document.typeKey}`

  return (
    <PublicSiteLayout
      title={document.seoTitle ?? (document.title || "Untitled")}
      description={document.seoDescription ?? document.description}
      canonicalUrl={canonicalUrl}
      alternates={alternates}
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
