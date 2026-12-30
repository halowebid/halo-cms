import type { ReactNode } from "react"

import { Head, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { MenuItem, SiteMenu } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Container } from "@/components/ui/container"
import {
  Menu,
  MenuLinkItem,
  MenuPopup,
  MenuTrigger,
} from "@/components/ui/menu"
import { Text } from "@/components/ui/text"
import { tokens } from "@/styles/tokens.stylex"

export function PublicMenuLink({ item }: { item: MenuItem }) {
  const isInternal = item.url.startsWith("/") && !item.openInNewTab

  if (isInternal) {
    return (
      <Link href={item.url} {...stylex.props(styles.navLink)}>
        {item.label}
      </Link>
    )
  }

  return (
    <a
      href={item.url}
      target={item.openInNewTab ? "_blank" : undefined}
      rel={item.openInNewTab ? "noopener noreferrer" : undefined}
      {...stylex.props(styles.navLink)}
    >
      {item.label}
    </a>
  )
}

export function PublicNavigation({ menu }: { menu: SiteMenu }) {
  return (
    <Box render={<nav aria-label={menu.name} />}>
      <Box render={<div {...stylex.props(styles.nav)} />}>
        {menu.items.map((item) => (
          <PublicMenuLink key={item.id} item={item} />
        ))}
      </Box>
      <Box render={<div {...stylex.props(styles.compact)} />}>
        <Menu>
          <MenuTrigger render={<Button size="sm" variant="outline" />}>
            {menu.name}
          </MenuTrigger>
          <MenuPopup align="end" sideOffset={4}>
            {menu.items.map((item) => (
              <MenuLinkItem
                key={item.id}
                href={item.url}
                target={item.openInNewTab ? "_blank" : undefined}
                rel="noopener noreferrer"
                render={
                  item.url.startsWith("/") && !item.openInNewTab ? (
                    <Link href={item.url} />
                  ) : undefined
                }
              >
                {item.label}
              </MenuLinkItem>
            ))}
          </MenuPopup>
        </Menu>
      </Box>
    </Box>
  )
}

export function PublicSiteLayout({
  title,
  description,
  canonicalUrl,
  alternates,
  headerMenu,
  footerMenu,
  children,
}: {
  title: string
  description?: string
  canonicalUrl?: string
  alternates?: { locale: string; url: string }[]
  headerMenu?: SiteMenu | null
  footerMenu?: SiteMenu | null
  children: ReactNode
}) {
  const {
    props: { name },
  } = usePage<{ name?: string }>()

  const siteName = name ?? "Halo CMS"
  const fullTitle = title ? `${title} | ${siteName}` : siteName

  return (
    <>
      <Head title={fullTitle}>
        {description && <meta name="description" content={description} />}
        {canonicalUrl && <link rel="canonical" href={canonicalUrl} />}
        {alternates?.map((alternate) => (
          <link
            key={alternate.locale}
            rel="alternate"
            hrefLang={alternate.locale}
            href={alternate.url}
          />
        ))}
        <meta property="og:title" content={fullTitle} />
        {description && (
          <meta property="og:description" content={description} />
        )}
        {canonicalUrl && <meta property="og:url" content={canonicalUrl} />}
      </Head>
      <Box render={<div {...stylex.props(styles.shell)} />}>
        <Box render={<header {...stylex.props(styles.header)} />}>
          <Container>
            <Box render={<div {...stylex.props(styles.headerInner)} />}>
              <Link href="/" {...stylex.props(styles.brand)}>
                {siteName}
              </Link>
              {headerMenu && headerMenu.items.length > 0 && (
                <PublicNavigation menu={headerMenu} />
              )}
            </Box>
          </Container>
        </Box>
        <Box render={<main {...stylex.props(styles.main)} />}>
          <Container>{children}</Container>
        </Box>
        <Box render={<footer {...stylex.props(styles.footer)} />}>
          <Container>
            <Box render={<div {...stylex.props(styles.footerInner)} />}>
              <Text size="small" tone="muted">
                {siteName}
              </Text>
              {footerMenu && footerMenu.items.length > 0 && (
                <PublicNavigation menu={footerMenu} />
              )}
            </Box>
          </Container>
        </Box>
      </Box>
    </>
  )
}

const styles = stylex.create({
  shell: {
    minBlockSize: "100dvh",
    display: "flex",
    flexDirection: "column",
    backgroundColor: tokens["--background"],
    color: tokens["--foreground"],
  },
  header: {
    borderBottomColor: tokens["--border"],
    borderBottomStyle: "solid",
    borderBottomWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 3.5)`,
  },
  headerInner: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 4)`,
  },
  brand: {
    color: tokens["--foreground"],
    fontFamily: tokens["--font-heading"],
    fontSize: "1.125rem",
    fontWeight: 600,
    textDecorationLine: "none",
  },
  compact: {
    display: { default: "none", "@media (max-width: 40rem)": "block" },
  },
  nav: {
    display: { default: "flex", "@media (max-width: 40rem)": "none" },
    flexWrap: "wrap",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 4)`,
  },
  navLink: {
    color: tokens["--muted-foreground"],
    fontSize: "0.9375rem",
    textDecorationLine: "none",
  },
  main: {
    flexGrow: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 8)`,
  },
  footer: {
    borderTopColor: tokens["--border"],
    borderTopStyle: "solid",
    borderTopWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 5)`,
  },
  footerInner: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
})
