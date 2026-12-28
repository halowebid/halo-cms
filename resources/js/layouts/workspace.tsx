import type { ReactNode } from "react"

import { Head, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import {
  ArrowUpRightIcon,
  FileTextIcon,
  LayoutDashboardIcon,
  LayersIcon,
  MenuIcon,
  SettingsIcon,
  UsersIcon,
  XIcon,
} from "lucide-react"
import { useState } from "react"

import { BrandLogo } from "@/components/brand-logo"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { UserMenu } from "@/components/user-menu"
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

export function Workspace({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  const {
    url,
    props: { name, menuManageCMS, contentNavigation },
  } = usePage<{
    name: string
    menuManageCMS: boolean
    contentNavigation?: { id: string; plural: string }[]
  }>()

  const [open, setOpen] = useState(false)
  const path = url.split("?")[0] ?? url
  const toggle = useEventCallback(() => setOpen(!open))
  const close = useEventCallback(() => setOpen(false))

  return (
    <>
      <Head title={`${title} | ${name}`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <Box render={<div {...stylex.props(styles.workspace)} />}>
        <Box render={<header {...stylex.props(styles.header)} />}>
          <HStack>
            <Box render={<div {...stylex.props(styles.mobile)} />}>
              <Button
                size="icon"
                variant="ghost"
                aria-label="Toggle navigation"
                aria-controls="workspace-nav"
                aria-expanded={open}
                onClick={toggle}
              >
                {open ? (
                  <XIcon aria-hidden size={18} />
                ) : (
                  <MenuIcon aria-hidden size={18} />
                )}
              </Button>
            </Box>
            <BrandLogo />
            <Box render={<div {...stylex.props(styles.name)} />}>
              <Text variant="label">{name}</Text>
            </Box>
          </HStack>
          <HStack>
            <Button render={<Link href="/" />} variant="ghost">
              View site <ArrowUpRightIcon aria-hidden size={16} />
            </Button>
            <UserMenu />
          </HStack>
        </Box>
        <Box
          render={
            <nav
              id="workspace-nav"
              aria-label="CMS workspace"
              {...stylex.props(styles.sidebar, open && styles.open)}
            />
          }
        >
          <WorkspaceLink
            href="/dashboard"
            title="Overview"
            icon={LayoutDashboardIcon}
            active={path === "/dashboard"}
            close={close}
          />
          {menuManageCMS && (
            <>
              <Box render={<div {...stylex.props(styles.group)} />}>
                <Text variant="eyebrow" tone="muted">
                  Content
                </Text>
              </Box>
              <WorkspaceLink
                href="/dashboard/post-types"
                title="Post types"
                icon={LayersIcon}
                active={path.startsWith("/dashboard/post-types")}
                close={close}
              />
              {contentNavigation?.map(({ id, plural }) => (
                <WorkspaceLink
                  key={id}
                  href={`/dashboard/content/${id}`}
                  title={plural}
                  icon={FileTextIcon}
                  active={
                    path.split("/")[3] === id &&
                    path.startsWith("/dashboard/content/")
                  }
                  close={close}
                />
              ))}
              <Box render={<div {...stylex.props(styles.group)} />}>
                <Text variant="eyebrow" tone="muted">
                  Administration
                </Text>
              </Box>
              <WorkspaceLink
                href="/dashboard/users"
                title="Users"
                icon={UsersIcon}
                active={path === "/dashboard/users"}
                close={close}
              />
              <WorkspaceLink
                href="/dashboard/settings"
                title="Settings"
                icon={SettingsIcon}
                active={path === "/dashboard/settings"}
                close={close}
              />
            </>
          )}
        </Box>
        <Box render={<main {...stylex.props(styles.main)} />}>
          <Stack>
            <Heading
              render={
                <h1 id="page-heading" tabIndex={-1}>
                  {title}
                </h1>
              }
            />
            {children}
          </Stack>
        </Box>
      </Box>
    </>
  )
}

export function WorkspaceLink({
  href,
  title,
  icon: Icon,
  active,
  close,
}: {
  href: string
  title: string
  icon: typeof FileTextIcon
  active: boolean
  close: () => void
}) {
  return (
    <Link
      href={href}
      onClick={close}
      aria-current={active ? "page" : undefined}
      {...stylex.props(styles.link, active && styles.active)}
    >
      <Icon size={17} aria-hidden />
      {title}
    </Link>
  )
}

const styles = stylex.create({
  workspace: {
    minBlockSize: "100svh",
    display: "grid",
    gridTemplateColumns: {
      default: "minmax(0,1fr)",
      "@media (min-width: 48rem)": "15rem minmax(0,1fr)",
    },
    gridTemplateRows: {
      default: "auto auto 1fr",
      "@media (min-width: 48rem)": "auto 1fr",
    },
  },
  header: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: "0.5rem",
    flexWrap: "wrap",
    gridColumn: "1 / -1",
    paddingBlock: "0.75rem",
    paddingInline: "clamp(0.75rem,3vw,1.5rem)",
    borderBlockEndStyle: "solid",
    borderBlockEndColor: tokens["--border"],
    borderBlockEndWidth: 1,
  },
  name: { overflowWrap: "anywhere", maxInlineSize: "40vw" },
  mobile: {
    display: { default: "block", "@media (min-width: 48rem)": "none" },
  },
  sidebar: {
    display: { default: "none", "@media (min-width: 48rem)": "flex" },
    flexDirection: "column",
    gap: "0.25rem",
    padding: "1.25rem 0.875rem",
    backgroundColor: tokens["--muted"],
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: {
      default: "0 0 1px",
      "@media (min-width: 48rem)": "0 1px 0 0",
    },
  },
  open: { display: "flex" },
  group: { marginBlockStart: "1.5rem", padding: "0.5rem 0.75rem" },
  link: {
    display: "flex",
    alignItems: "center",
    gap: "0.75rem",
    padding: "0.625rem 0.75rem",
    borderRadius: tokens["--radius-sm"],
    textDecoration: "none",
    fontSize: "0.875rem",
    fontWeight: 500,
    overflowWrap: "anywhere",
    color: tokens["--foreground"],
    backgroundColor: { default: "transparent", ":hover": tokens["--accent"] },
  },
  active: {
    backgroundColor: tokens["--card"],
    boxShadow: tokens["--shadow-md"],
  },
  main: {
    padding: "clamp(1rem,4vw,3.5rem)",
    inlineSize: "100%",
    maxInlineSize: "68rem",
    marginInline: "auto",
    overflowWrap: "anywhere",
  },
})
