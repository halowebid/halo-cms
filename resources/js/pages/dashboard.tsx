import { Head, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import { type OIDCMemberPage, OIDCMembers } from "@/components/oidc-members"
import { type MemberPage, PasswordMembers } from "@/components/password-members"
import {
  SiteSettingsForm,
  type SiteSettings,
} from "@/components/site-settings-form"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { tokens } from "@/styles/tokens.stylex"

const sections = {
  overview: {
    href: "/dashboard",
    title: "Overview",
    description:
      "Your CMS is ready. Open Settings or Users from the workspace navigation.",
  },
  postTypes: {
    href: "/dashboard/post-types",
    title: "Post types",
    description: "Design post types and manage content.",
  },
  settings: {
    href: "/dashboard/settings",
    title: "Settings",
    description: "Settings editing is not available yet.",
  },
  users: {
    href: "/dashboard/users",
    title: "Users",
    description:
      "User management is not available yet. No user records are shown here.",
  },
}

type Section = keyof typeof sections

interface DashboardProps {
  section: Section
  name: string
  menuSignedIn: boolean
  menuManageCMS: boolean
  members?: MemberPage
  oidcMembers?: OIDCMemberPage
  adminID?: string
  appURL?: string
  site?: SiteSettings
  siteStatus?: string
}

export function Dashboard({
  section,
  name,
  menuSignedIn,
  menuManageCMS,
  members,
  oidcMembers,
  adminID,
  appURL,
  site,
  siteStatus,
}: DashboardProps) {
  const active = sections[section]

  const navigation = menuManageCMS
    ? Object.values(sections)
    : [sections.overview]

  return (
    <>
      <Head title={`${active.title} | ${name}`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <Box render={<div {...stylex.props(styles.workspace)} />}>
        <Box render={<header {...stylex.props(styles.header)} />}>
          <Text variant="label">{name}</Text>
          <HStack>
            <Button render={<Link href="/" />} variant="outline">
              View site
            </Button>
            {menuSignedIn && (
              <Button render={<Link href="/account" />} variant="outline">
                Account
              </Button>
            )}
          </HStack>
        </Box>
        <Box render={<div {...stylex.props(styles.body)} />}>
          <Box
            render={
              <nav
                aria-label="CMS workspace"
                {...stylex.props(styles.navigation)}
              />
            }
          >
            {navigation.map(({ href, title }) => (
              <Button
                key={href}
                render={
                  <Link
                    aria-current={href === active.href ? "page" : undefined}
                    href={href}
                  />
                }
                variant={href === active.href ? "default" : "outline"}
              >
                {title}
              </Button>
            ))}
          </Box>
          <Box render={<main {...stylex.props(styles.panel)} />}>
            <Stack>
              <Heading
                render={
                  <h1 id="page-heading" tabIndex={-1}>
                    {active.title}
                  </h1>
                }
              />
              <DashboardContent
                section={section}
                menuManageCMS={menuManageCMS}
                appURL={appURL}
                site={site}
                siteStatus={siteStatus}
                members={members}
                adminID={adminID}
                oidcMembers={oidcMembers}
              />
            </Stack>
          </Box>
        </Box>
      </Box>
    </>
  )
}

export function DashboardContent({
  section,
  menuManageCMS,
  appURL,
  site,
  siteStatus,
  members,
  adminID,
  oidcMembers,
}: Omit<DashboardProps, "name" | "menuSignedIn">) {
  if (section === "settings" && site && appURL) {
    return <SiteSettingsForm appURL={appURL} site={site} status={siteStatus} />
  }

  if (section === "users" && members && adminID) {
    return <PasswordMembers members={members} adminID={adminID} />
  }

  if (section === "users" && oidcMembers) {
    return <OIDCMembers members={oidcMembers} />
  }

  return (
    <Text tone="muted">
      {section === "overview" && !menuManageCMS
        ? "Your CMS is ready."
        : sections[section].description}
    </Text>
  )
}

export { Dashboard as default }

const styles = stylex.create({
  header: {
    display: "grid",
    alignItems: "center",
    borderBottomColor: tokens["--border"],
    borderBottomStyle: "solid",
    borderBottomWidth: 1,
    gap: `calc(${tokens["--spacing"]} * 3)`,
    gridTemplateColumns: {
      default: "minmax(0, 1fr)",
      "@media (min-width: 48rem)": "minmax(0, 1fr) auto",
    },
    marginBlockEnd: `calc(${tokens["--spacing"]} * 5)`,
    overflowWrap: "anywhere",
    paddingBlockEnd: `calc(${tokens["--spacing"]} * 4)`,
  },
  body: {
    alignItems: "start",
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 4)`,
    gridTemplateColumns: {
      default: "minmax(0, 1fr)",
      "@media (min-width: 48rem)": "10rem minmax(0, 1fr)",
    },
  },
  navigation: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    gridTemplateColumns: {
      default: "repeat(auto-fit, minmax(min(100%, 7rem), 1fr))",
      "@media (min-width: 48rem)": "minmax(0, 1fr)",
    },
  },
  workspace: {
    marginInline: "auto",
    maxInlineSize: "64rem",
    padding: "clamp(1rem, 5vw, 3rem)",
  },
  panel: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-lg"],
    borderStyle: "solid",
    borderWidth: 1,
    overflowWrap: "anywhere",
    padding: "clamp(1rem, 4vw, 2rem)",
  },
})
