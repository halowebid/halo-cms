import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import {
  PlusIcon,
  LayersIcon,
  FileTextIcon,
  Trash2Icon,
  ChevronRightIcon,
} from "lucide-react"

import type { RoleSummary } from "@/types/content"

import { BackupSettings } from "@/components/backup-settings"
import { type OIDCMemberPage, OIDCMembers } from "@/components/oidc-members"
import { type MemberPage, PasswordMembers } from "@/components/password-members"
import { type RoleAssignment, RolesPanel } from "@/components/roles-panel"
import {
  SiteSettingsForm,
  type SiteSettings,
} from "@/components/site-settings-form"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

const sections = { overview: "Overview", settings: "Settings", users: "Users" }

interface DashboardProps {
  section: keyof typeof sections
  menuManageCMS: boolean
  menuManageContent?: boolean
  overview?: Overview
  members?: MemberPage
  oidcMembers?: OIDCMemberPage
  roles?: RoleSummary[]
  roleAssignments?: RoleAssignment[]
  adminID?: string
  appURL?: string
  site?: SiteSettings
  siteStatus?: string
}

export function Dashboard(props: DashboardProps) {
  return (
    <Workspace title={sections[props.section]}>
      <DashboardContent {...props} />
    </Workspace>
  )
}

export function DashboardContent({
  section,
  menuManageCMS,
  menuManageContent,
  overview,
  appURL,
  site,
  siteStatus,
  members,
  adminID,
  oidcMembers,
  roles,
  roleAssignments,
}: DashboardProps) {
  if (section === "settings" && site && appURL) {
    return (
      <Stack>
        <SiteSettingsForm appURL={appURL} site={site} status={siteStatus} />
        <BackupSettings />
      </Stack>
    )
  }

  if (section === "users" && members && adminID) {
    return (
      <Stack>
        <PasswordMembers members={members} adminID={adminID} />
        <RolesPanel
          adminID={adminID}
          assignments={roleAssignments}
          members={members}
          roles={roles}
        />
      </Stack>
    )
  }

  if (section === "users" && oidcMembers) {
    return (
      <Stack>
        <OIDCMembers members={oidcMembers} />
        <RolesPanel assignments={roleAssignments} roles={roles} />
      </Stack>
    )
  }

  if (section !== "overview")
    return (
      <Text tone="muted">
        {section === "users"
          ? "User management requires authentication."
          : "Site settings are read-only when authentication is off."}
      </Text>
    )

  if (!(menuManageContent ?? menuManageCMS) || !overview)
    return <Text tone="muted">Your CMS is ready.</Text>

  return <ContentOverview overview={overview} />
}

interface Overview {
  activeTypes: number
  drafts: number
  trashed: number
  recent: { id: string; typeId: string; title: string; plural: string }[]
}

export function ContentOverview({ overview }: { overview: Overview }) {
  const metrics = [
    {
      label: "Active post types",
      value: overview.activeTypes,
      icon: LayersIcon,
    },
    { label: "Private drafts", value: overview.drafts, icon: FileTextIcon },
    { label: "In trash", value: overview.trashed, icon: Trash2Icon },
  ]

  return (
    <Stack>
      <Box render={<div {...stylex.props(styles.metrics)} />}>
        {metrics.map(({ label, value, icon: Icon }) => (
          <Box key={label} render={<div {...stylex.props(styles.card)} />}>
            <Box render={<div {...stylex.props(styles.label)} />}>
              <Icon size={16} aria-hidden />
              <Text tone="muted" size="small">
                {label}
              </Text>
            </Box>
            <Box render={<div {...stylex.props(styles.count)} />}>{value}</Box>
          </Box>
        ))}
      </Box>
      <Box render={<section {...stylex.props(styles.card)} />}>
        <Stack>
          <Box render={<div {...stylex.props(styles.actions)} />}>
            <Heading render={<h2>Recent drafts</h2>} />
            <Button
              size="sm"
              variant="outline"
              render={<Link href="/dashboard/post-types" />}
            >
              Manage post types
            </Button>
          </Box>
          {overview.recent.length > 0 ? (
            <Box render={<ul {...stylex.props(styles.list)} />}>
              {overview.recent.map((entry) => (
                <Box key={entry.id} render={<li />}>
                  <Link
                    href={`/dashboard/content/${entry.typeId}/${entry.id}/edit`}
                    {...stylex.props(styles.row)}
                  >
                    <FileTextIcon aria-hidden size={18} />
                    <Box>
                      <Text variant="label">{entry.title || "Untitled"}</Text>
                      <Text tone="muted" size="small">
                        {entry.plural}
                      </Text>
                    </Box>
                    <ChevronRightIcon aria-hidden size={16} />
                  </Link>
                </Box>
              ))}
            </Box>
          ) : (
            <Stack>
              <Text tone="muted">
                {overview.activeTypes
                  ? "Open a post type to write your first draft."
                  : "Start with a template or design your own entry form."}
              </Text>
              <Box>
                <Button
                  render={
                    <Link
                      href={
                        overview.activeTypes
                          ? "/dashboard/post-types"
                          : "/dashboard/post-types/create"
                      }
                    />
                  }
                >
                  <PlusIcon size={16} aria-hidden />
                  {overview.activeTypes
                    ? "Choose a post type"
                    : "Create your first post type"}
                </Button>
              </Box>
            </Stack>
          )}
        </Stack>
      </Box>
    </Stack>
  )
}

export { Dashboard as default }

const styles = stylex.create({
  metrics: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%, 12rem),1fr))",
    gap: `calc(${tokens["--spacing"]} * 4)`,
  },
  card: {
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
    padding: "clamp(1rem,2vw,1.5rem)",
  },
  label: {
    display: "flex",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    color: tokens["--muted-foreground"],
  },
  count: {
    fontSize: "2rem",
    fontWeight: 500,
    letterSpacing: "-0.04em",
    marginBlockStart: `calc(${tokens["--spacing"]} * 3)`,
    fontVariantNumeric: "tabular-nums",
  },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  list: { padding: 0, margin: 0, listStyle: "none" },
  row: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0,1fr) auto",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    paddingBlock: `calc(${tokens["--spacing"]} * 4)`,
    paddingInline: `calc(${tokens["--spacing"]} * 2)`,
    borderBlockStartColor: tokens["--border"],
    borderBlockStartWidth: 1,
    borderBlockStartStyle: "solid",
    textDecoration: "none",
    color: tokens["--foreground"],
    backgroundColor: { default: "transparent", ":hover": tokens["--accent"] },
  },
})
