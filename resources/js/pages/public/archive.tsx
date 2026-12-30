import { Link } from "@inertiajs/react"

import type { SiteMenu } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { PublicSiteLayout } from "@/layouts/public-site"

interface ArchiveItem {
  documentId: string
  typeKey: string
  title: string
  locale: string
}

export function PublicArchivePage({
  term,
  items,
  count,
  page,
  hasMore,
  locale,
  headerMenu,
  footerMenu,
  canonicalUrl,
}: {
  term: { name: string }
  items: ArchiveItem[]
  count: number
  page: number
  hasMore: boolean
  locale: string
  headerMenu?: SiteMenu | null
  footerMenu?: SiteMenu | null
  canonicalUrl?: string
}) {
  function pageUrl(number: number) {
    const params = new URLSearchParams({ page: String(number) })

    if (locale) params.set("locale", locale)

    return `?${params.toString()}`
  }

  return (
    <PublicSiteLayout
      title={term.name}
      description={`Published entries for ${term.name}.`}
      canonicalUrl={canonicalUrl}
      headerMenu={headerMenu}
      footerMenu={footerMenu}
    >
      <Stack>
        <Heading render={<h1>{term.name}</h1>} />
        <Text>{count} published entries</Text>
        {items.length === 0 ? (
          <Text tone="muted">No published entries on this page.</Text>
        ) : (
          <Stack>
            {items.map((item) => (
              <Box key={item.documentId} render={<article />}>
                <Heading
                  render={
                    <h2>
                      <Link
                        href={`/content/${encodeURIComponent(item.typeKey)}/${encodeURIComponent(item.documentId)}${item.locale ? `?locale=${encodeURIComponent(item.locale)}` : ""}`}
                      >
                        {item.title}
                      </Link>
                    </h2>
                  }
                />
              </Box>
            ))}
          </Stack>
        )}
        <Box render={<nav aria-label="Archive pages" />}>
          {page > 1 && <Link href={pageUrl(page - 1)}>Previous</Link>}{" "}
          {hasMore && <Link href={pageUrl(page + 1)}>Next</Link>}
        </Box>
      </Stack>
    </PublicSiteLayout>
  )
}

export { PublicArchivePage as default }
