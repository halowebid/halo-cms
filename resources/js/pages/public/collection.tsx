import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { PostType, PublishedSummary, SiteMenu } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { PublicSiteLayout } from "@/layouts/public-site"
import { tokens } from "@/styles/tokens.stylex"

export function PublicCollectionPage({
  postType,
  items,
  headerMenu,
  footerMenu,
  canonicalUrl,
  alternates,
  locale,
}: {
  postType: PostType
  items: PublishedSummary[]
  headerMenu?: SiteMenu | null
  footerMenu?: SiteMenu | null
  canonicalUrl?: string
  alternates?: { locale: string; url: string }[]
  locale?: string
}) {
  const localeQuery = locale ? `?locale=${encodeURIComponent(locale)}` : ""

  return (
    <PublicSiteLayout
      title={postType.plural}
      description={`Published ${postType.plural.toLowerCase()}.`}
      canonicalUrl={canonicalUrl}
      alternates={alternates}
      headerMenu={headerMenu}
      footerMenu={footerMenu}
    >
      <Box render={<div {...stylex.props(styles.wrap)} />}>
        <Stack>
          <Heading render={<h1>{postType.plural}</h1>} />
          {items.length === 0 ? (
            <Text tone="muted">
              No published {postType.plural.toLowerCase()} yet.
            </Text>
          ) : (
            <Stack>
              {items.map((item) => (
                <Box
                  key={item.documentId}
                  render={<article {...stylex.props(styles.card)} />}
                >
                  <Stack>
                    <Heading
                      render={
                        <h2>
                          <Link
                            href={`/content/${postType.key}/${item.slug}${localeQuery}`}
                            {...stylex.props(styles.link)}
                          >
                            {item.title || "Untitled"}
                          </Link>
                        </h2>
                      }
                    />
                    {item.description && (
                      <Text tone="muted">{item.description}</Text>
                    )}
                  </Stack>
                </Box>
              ))}
            </Stack>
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
  },
  card: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 4)`,
  },
  link: {
    color: tokens["--foreground"],
    textDecorationLine: "none",
  },
})

export { PublicCollectionPage as default }
