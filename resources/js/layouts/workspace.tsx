import type { ReactNode } from "react"

import { Head, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import {
  ArrowUpRightIcon,
  ChevronRightIcon,
  ChevronsUpDownIcon,
  CircleUserRoundIcon,
  FileTextIcon,
  LayoutDashboardIcon,
  LayersIcon,
  PlusIcon,
  SettingsIcon,
  UsersIcon,
} from "lucide-react"

import { BrandLogo } from "@/components/brand-logo"
import { Box } from "@/components/ui/box"
import { Heading } from "@/components/ui/heading"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuText,
  SidebarProvider,
  SidebarRail,
  SidebarSeparator,
  SidebarTrigger,
  sidebarSlotStyles,
  useSidebar,
} from "@/components/ui/sidebar"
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
    props: { name },
  } = usePage<{ name: string }>()

  return (
    <>
      <Head title={`${title} | ${name}`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <SidebarProvider>
        <WorkspaceSidebar />
        <SidebarInset>
          <Box render={<header {...stylex.props(styles.header)} />}>
            <SidebarTrigger />
            <Box render={<span {...stylex.props(styles.crumb)} />}>
              Workspace
            </Box>
            <ChevronRightIcon size={14} aria-hidden />
            <Text size="small" variant="label">
              {title}
            </Text>
          </Box>
          <Box render={<div {...stylex.props(styles.main)} />}>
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
        </SidebarInset>
      </SidebarProvider>
    </>
  )
}

export function WorkspaceSidebar() {
  const {
    url,
    props: { name, menuManageCMS, menuSignedIn, contentNavigation },
  } = usePage<{
    name: string
    menuManageCMS: boolean
    menuSignedIn: boolean
    contentNavigation?: { id: string; plural: string }[]
  }>()

  const { setOpenMobile, state, isMobile } = useSidebar()
  const close = useEventCallback(() => setOpenMobile(false))
  const path = url.split("?")[0] ?? url
  const compact = !isMobile && state === "collapsed"

  return (
    <Sidebar variant="inset" collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              size="lg"
              tooltip={name}
              render={
                <Link aria-label={name} href="/dashboard" onClick={close} />
              }
            >
              <BrandLogo />
              {!compact && <SidebarMenuText>{name}</SidebarMenuText>}
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <Box render={<nav aria-label="CMS workspace" />}>
          <SidebarGroup>
            <SidebarMenu>
              <WorkspaceLink
                href="/dashboard"
                title="Overview"
                icon={LayoutDashboardIcon}
                active={path === "/dashboard"}
              />
              {menuManageCMS && (
                <WorkspaceLink
                  href="/dashboard/post-types/create"
                  title="New post type"
                  icon={PlusIcon}
                  active={path === "/dashboard/post-types/create"}
                />
              )}
            </SidebarMenu>
          </SidebarGroup>
          {menuManageCMS && (
            <>
              <SidebarGroup>
                <SidebarGroupLabel>Content</SidebarGroupLabel>
                <SidebarMenu>
                  <WorkspaceLink
                    href="/dashboard/post-types"
                    title="Post types"
                    icon={LayersIcon}
                    active={
                      path.startsWith("/dashboard/post-types") &&
                      !path.endsWith("/create")
                    }
                  />
                  {contentNavigation?.map(({ id, plural }) => (
                    <WorkspaceLink
                      key={id}
                      href={`/dashboard/content/${id}`}
                      title={plural}
                      icon={FileTextIcon}
                      active={path.startsWith(`/dashboard/content/${id}`)}
                    />
                  ))}
                </SidebarMenu>
              </SidebarGroup>
              <SidebarGroup>
                <SidebarGroupLabel>Administration</SidebarGroupLabel>
                <SidebarMenu>
                  <WorkspaceLink
                    href="/dashboard/users"
                    title="Users"
                    icon={UsersIcon}
                    active={path === "/dashboard/users"}
                  />
                  <WorkspaceLink
                    href="/dashboard/settings"
                    title="Settings"
                    icon={SettingsIcon}
                    active={path === "/dashboard/settings"}
                  />
                </SidebarMenu>
              </SidebarGroup>
            </>
          )}
        </Box>
      </SidebarContent>
      <SidebarFooter>
        <SidebarMenu>
          <WorkspaceLink
            href="/"
            title="View site"
            icon={ArrowUpRightIcon}
            active={false}
          />
        </SidebarMenu>
        <SidebarSeparator />
        <SidebarMenu>
          <SidebarMenuItem>
            <UserMenu
              trigger={
                <SidebarMenuButton size="lg">
                  <CircleUserRoundIcon
                    {...stylex.props(sidebarSlotStyles.icon)}
                    aria-hidden
                  />
                  {!compact && (
                    <>
                      <SidebarMenuText>
                        {menuSignedIn ? "My account" : "Preferences"}
                      </SidebarMenuText>
                      <ChevronsUpDownIcon
                        {...stylex.props(sidebarSlotStyles.icon)}
                        aria-hidden
                      />
                    </>
                  )}
                </SidebarMenuButton>
              }
            />
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}

export function WorkspaceLink({
  href,
  title,
  icon: Icon,
  active,
}: {
  href: string
  title: string
  icon: typeof FileTextIcon
  active: boolean
}) {
  const { setOpenMobile } = useSidebar()
  const close = useEventCallback(() => setOpenMobile(false))

  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        tooltip={title}
        isActive={active}
        render={
          <Link
            href={href}
            aria-label={title}
            onClick={close}
            aria-current={active ? "page" : undefined}
          />
        }
      >
        <Icon {...stylex.props(sidebarSlotStyles.icon)} aria-hidden />
        <SidebarMenuText>{title}</SidebarMenuText>
      </SidebarMenuButton>
    </SidebarMenuItem>
  )
}

const styles = stylex.create({
  header: {
    display: "flex",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    minBlockSize: "3.5rem",
    paddingInline: `calc(${tokens["--spacing"]} * 4)`,
    borderBlockEndStyle: "solid",
    borderBlockEndColor: tokens["--border"],
    borderBlockEndWidth: 1,
    overflowWrap: "anywhere",
  },
  crumb: { fontSize: "0.875rem", color: tokens["--muted-foreground"] },
  main: {
    padding: "clamp(1rem,4vw,3rem)",
    inlineSize: "100%",
    maxInlineSize: "68rem",
    marginInline: "auto",
    overflowWrap: "anywhere",
  },
})
