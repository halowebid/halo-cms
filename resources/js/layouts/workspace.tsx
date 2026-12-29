import type { ReactNode } from "react"

import { Head, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import {
  ArrowLeftRightIcon,
  ArrowUpRightIcon,
  ChevronRightIcon,
  CornerUpRightIcon,
  FileTextIcon,
  ImageIcon,
  KeyRoundIcon,
  LayoutDashboardIcon,
  LayersIcon,
  MenuIcon,
  PanelLeftCloseIcon,
  PanelLeftOpenIcon,
  PlusIcon,
  SettingsIcon,
  TagIcon,
  UsersIcon,
} from "lucide-react"
import { useState, useSyncExternalStore } from "react"

import { BrandLogo } from "@/components/brand-logo"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { ScrollArea } from "@/components/ui/scroll-area"
import {
  Sheet,
  SheetPopup,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"
import { Stack } from "@/components/ui/stack"
import { UserMenu } from "@/components/user-menu"
import { useEventCallback } from "@/hooks/use-event-callback"

import { styles } from "./workspace.styles"

const narrow = "(max-width: 720px)"

function subscribe(change: () => void) {
  const media = matchMedia(narrow)
  media.addEventListener("change", change)

  return () => media.removeEventListener("change", change)
}

function phone() {
  return matchMedia(narrow).matches
}

function desktop() {
  return false
}

export function Workspace({
  title,
  actions,
  children,
}: {
  title: string
  actions?: ReactNode
  children: ReactNode
}) {
  const {
    props: { name },
  } = usePage<{ name: string }>()

  const mobile = useSyncExternalStore(subscribe, phone, desktop)
  const [collapsed, setCollapsed] = useState(false)
  const [open, setOpen] = useState(false)
  const close = useEventCallback(() => setOpen(false))
  const toggle = useEventCallback(() => setCollapsed(!collapsed))
  const Toggle = collapsed ? PanelLeftOpenIcon : PanelLeftCloseIcon

  return (
    <>
      <Head title={`${title} | ${name}`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <Box
        render={
          <div {...stylex.props(styles.shell, collapsed && styles.collapsed)} />
        }
      >
        {!mobile && !collapsed && (
          <Box
            render={
              <aside id="workspace-sidebar" {...stylex.props(styles.sidebar)} />
            }
          >
            <WorkspaceNavigation onNavigate={close} />
          </Box>
        )}
        <Box render={<main {...stylex.props(styles.main)} />}>
          <Box render={<header {...stylex.props(styles.toolbar)} />}>
            <Box render={<div {...stylex.props(styles.location)} />}>
              {mobile ? (
                <Sheet open={open} onOpenChange={setOpen}>
                  <SheetTrigger
                    render={
                      <Button
                        variant="ghost"
                        size="icon"
                        aria-label="Open navigation"
                      />
                    }
                  >
                    <PanelLeftOpenIcon size={18} aria-hidden />
                  </SheetTrigger>
                  <SheetPopup
                    side="left"
                    frameTitle={<SheetTitle>Navigation</SheetTitle>}
                    xstyle={styles.drawer}
                  >
                    <WorkspaceNavigation onNavigate={close} />
                  </SheetPopup>
                </Sheet>
              ) : (
                <Button
                  size="icon"
                  variant="ghost"
                  aria-label={
                    collapsed ? "Open navigation" : "Collapse navigation"
                  }
                  aria-expanded={!collapsed}
                  aria-controls={collapsed ? undefined : "workspace-sidebar"}
                  onClick={toggle}
                >
                  <Toggle size={18} aria-hidden />
                </Button>
              )}
              <Box render={<span {...stylex.props(styles.name)} />}>{name}</Box>
              <ChevronRightIcon size={15} aria-hidden />
              <strong {...stylex.props(styles.current)}>{title}</strong>
            </Box>
            <UserMenu />
          </Box>
          <Box render={<div {...stylex.props(styles.body)} />}>
            <Stack>
              <Box render={<div {...stylex.props(styles.pageHeader)} />}>
                <Heading
                  render={
                    <h1 id="page-heading" tabIndex={-1}>
                      {title}
                    </h1>
                  }
                />
                {actions}
              </Box>
              {children}
            </Stack>
          </Box>
        </Box>
      </Box>
    </>
  )
}

export function WorkspaceNavigation({
  onNavigate,
}: {
  onNavigate: () => void
}) {
  const {
    url,
    props: {
      menuManageCMS,
      menuDesignTypes,
      menuManageContent,
      contentNavigation,
    },
  } = usePage<{
    menuManageCMS: boolean
    menuDesignTypes?: boolean
    menuManageContent?: boolean
    contentNavigation?: { id: string; plural: string }[]
  }>()

  const canDesign = menuDesignTypes ?? menuManageCMS
  const canManageContent = menuManageContent ?? menuManageCMS
  const path = url.split("?")[0] ?? url

  return (
    <ScrollArea aria-label="Sidebar" overscrollContain>
      <Box render={<div {...stylex.props(styles.content)} />}>
        <Box render={<div {...stylex.props(styles.brand)} />}>
          <BrandLogo />
          <strong {...stylex.props(styles.brandName)}>Halo CMS</strong>
        </Box>
        <Box render={<nav aria-label="CMS workspace" />}>
          <Box render={<div {...stylex.props(styles.topActions)} />}>
            {canDesign && (
              <Button
                variant="outline"
                render={
                  <Link
                    href="/dashboard/post-types/create"
                    onClick={onNavigate}
                  />
                }
              >
                <PlusIcon size={18} aria-hidden />
                New post type
              </Button>
            )}
            <WorkspaceLink
              href="/"
              title="View site"
              icon={ArrowUpRightIcon}
              active={false}
              onNavigate={onNavigate}
            />
          </Box>
          <Box render={<div {...stylex.props(styles.items)} />}>
            <WorkspaceLink
              href="/dashboard"
              title="Overview"
              icon={LayoutDashboardIcon}
              active={path === "/dashboard"}
              onNavigate={onNavigate}
            />
            {canDesign && (
              <WorkspaceLink
                href="/dashboard/post-types"
                title="Post types"
                icon={LayersIcon}
                active={path.startsWith("/dashboard/post-types")}
                onNavigate={onNavigate}
              />
            )}
            {canManageContent && (
              <>
                <WorkspaceLink
                  href="/dashboard/media"
                  title="Media library"
                  icon={ImageIcon}
                  active={path.startsWith("/dashboard/media")}
                  onNavigate={onNavigate}
                />
                <WorkspaceLink
                  href="/dashboard/taxonomies"
                  title="Taxonomies"
                  icon={TagIcon}
                  active={path.startsWith("/dashboard/taxonomies")}
                  onNavigate={onNavigate}
                />
                <WorkspaceLink
                  href="/dashboard/menus"
                  title="Menus"
                  icon={MenuIcon}
                  active={path.startsWith("/dashboard/menus")}
                  onNavigate={onNavigate}
                />
                <WorkspaceLink
                  href="/dashboard/redirects"
                  title="Redirects"
                  icon={CornerUpRightIcon}
                  active={path.startsWith("/dashboard/redirects")}
                  onNavigate={onNavigate}
                />
              </>
            )}
          </Box>
          {canManageContent && (
            <Box
              render={<div {...stylex.props(styles.items, styles.section)} />}
            >
              <Box render={<div {...stylex.props(styles.sectionHeader)} />}>
                <strong>Content</strong>
                {canDesign && (
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Add post type"
                    render={
                      <Link
                        href="/dashboard/post-types/create"
                        onClick={onNavigate}
                      />
                    }
                  >
                    <PlusIcon aria-hidden size={16} />
                  </Button>
                )}
              </Box>
              {contentNavigation?.map(({ id, plural }) => (
                <WorkspaceLink
                  key={id}
                  href={`/dashboard/content/${id}`}
                  title={plural}
                  icon={FileTextIcon}
                  active={path.startsWith(`/dashboard/content/${id}`)}
                  onNavigate={onNavigate}
                />
              ))}
              {!contentNavigation?.length && (
                <Box render={<div {...stylex.props(styles.empty)} />}>
                  No active post types
                </Box>
              )}
            </Box>
          )}
          {menuManageCMS && (
            <Box
              render={<div {...stylex.props(styles.items, styles.section)} />}
            >
              <Box render={<div {...stylex.props(styles.sectionHeader)} />}>
                <strong>Administration</strong>
              </Box>
              <WorkspaceLink
                href="/dashboard/users"
                title="Users"
                icon={UsersIcon}
                active={path === "/dashboard/users"}
                onNavigate={onNavigate}
              />
              <WorkspaceLink
                href="/dashboard/migrations/wordpress"
                title="Migrations"
                icon={ArrowLeftRightIcon}
                active={path.startsWith("/dashboard/migrations")}
                onNavigate={onNavigate}
              />
              <WorkspaceLink
                href="/dashboard/integrations"
                title="API & Webhooks"
                icon={KeyRoundIcon}
                active={path.startsWith("/dashboard/integrations")}
                onNavigate={onNavigate}
              />
              <WorkspaceLink
                href="/dashboard/settings"
                title="Settings"
                icon={SettingsIcon}
                active={path === "/dashboard/settings"}
                onNavigate={onNavigate}
              />
            </Box>
          )}
        </Box>
      </Box>
    </ScrollArea>
  )
}

export function WorkspaceLink({
  href,
  title,
  icon: Icon,
  active,
  onNavigate,
}: {
  href: string
  title: string
  icon: typeof FileTextIcon
  active: boolean
  onNavigate: () => void
}) {
  return (
    <Button
      variant={active ? "default" : "ghost"}
      render={
        <Link
          href={href}
          onClick={onNavigate}
          aria-current={active ? "page" : undefined}
        />
      }
    >
      <Icon size={17} aria-hidden />
      <Box render={<span {...stylex.props(styles.itemName)} />}>{title}</Box>
    </Button>
  )
}
