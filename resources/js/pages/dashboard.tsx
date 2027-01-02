import { Form, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { PlusIcon, FileTextIcon, ChevronRightIcon } from "lucide-react"

import type { RoleSummary } from "@/types/content"

import { BackupSettings } from "@/components/backup-settings"
import { type OIDCMemberPage, OIDCMembers } from "@/components/oidc-members"
import { type MemberPage, PasswordMembers } from "@/components/password-members"
import { type RoleAssignment, RolesPanel } from "@/components/roles-panel"
import {
  SiteSettingsForm,
  type SiteSettings,
} from "@/components/site-settings-form"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"
import { isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

const sections = {
  roles: "Roles",
  overview: "Overview",
  settings: "Settings",
  users: "Users",
}

interface DashboardProps {
  section: keyof typeof sections
  menuManageCMS: boolean
  menuManageContent?: boolean
  overview?: Overview
  members?: MemberPage
  staffSearch?: string
  staffStatus?: string
  staffRole?: string
  staffSort?: string
  oidcMembers?: OIDCMemberPage
  roles?: RoleSummary[]
  roleCounts?: Record<string, number>
  roleAssignments?: RoleAssignment[]
  adminID?: string
  appURL?: string
  site?: SiteSettings
  siteStatus?: string
}

export function Dashboard(props: DashboardProps) {
  return (
    <Workspace title={sections[props.section]}>
      {props.section === "roles" ? (
        <RolesPanel roles={props.roles} counts={props.roleCounts} standalone />
      ) : (
        <DashboardContent {...props} />
      )}
    </Workspace>
  )
}

export function SiteSettingsSection({
  appURL,
  site,
  status,
  isAdmin,
}: {
  appURL: string
  site: SiteSettings
  status?: string
  isAdmin: boolean
}) {
  const {
    props: { adminPermissions },
  } = usePage<{ adminPermissions: string[] }>()

  return (
    <Stack>
      <SiteSettingsForm
        appURL={appURL}
        site={site}
        status={status}
        canUpdate={adminPermissions.includes("settings.update")}
      />
      {isAdmin && (
        <>
          <Link href="/dashboard/forms/contact">
            Contact form and private inquiries
          </Link>
          <BackupSettings />
        </>
      )}
    </Stack>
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
  staffSearch,
  staffStatus,
  staffRole,
  staffSort,
  adminID,
  oidcMembers,
  roles,
  roleAssignments,
}: DashboardProps) {
  if (section === "settings" && site && appURL) {
    return (
      <SiteSettingsSection
        appURL={appURL}
        site={site}
        status={siteStatus}
        isAdmin={menuManageCMS}
      />
    )
  }

  if (section === "users" && members && adminID) {
    return (
      <Stack>
        <StaffBulkResult />
        <PasswordMembers
          members={members}
          adminID={adminID}
          search={staffSearch}
          status={staffStatus}
          role={staffRole}
          roles={roles}
          sort={staffSort}
        />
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

interface RecentItem {
  id: string
  typeId: string
  title: string
  plural: string
  updatedAt?: string
  publishedAt?: string
}

interface Overview {
  activeTypes: number
  drafts: number
  published?: number
  modified?: number
  trashed: number
  recent: RecentItem[]
  recentlyPublished?: RecentItem[]
  assignedReviews?: {
    documentId: string
    typeId: string
    title: string
    locale: string
    stage: string
  }[]
  upcomingReleases?: {
    id: string
    name: string
    scheduledAt?: string
    timezone: string
  }[]
  personalLayout?: {
    widgetOrder: string[]
    hiddenWidgets: string[]
  }
}

const defaultWidgetOrder = [
  "metrics",
  "recent_updated",
  "recent_published",
  "assigned_reviews",
  "upcoming_releases",
]

const emptyRecent: RecentItem[] = []

const emptyReviews: NonNullable<Overview["assignedReviews"]> = []

const emptyReleases: NonNullable<Overview["upcomingReleases"]> = []

const emptyHidden: string[] = []

export function OverviewMetrics({ overview }: { overview: Overview }) {
  const metrics = [
    { label: "Active post types", value: overview.activeTypes },
    { label: "Drafts", value: overview.drafts },
    { label: "Published", value: overview.published ?? 0 },
    { label: "Modified", value: overview.modified ?? 0 },
    { label: "In trash", value: overview.trashed },
  ]

  return (
    <Box render={<div {...stylex.props(styles.metrics)} />}>
      {metrics.map(({ label, value }, index) => (
        <Box
          key={label}
          render={
            <div
              {...stylex.props(styles.metric, index > 0 && styles.divider)}
            />
          }
        >
          <Text tone="muted" size="small">
            {label}
          </Text>
          <Box render={<div {...stylex.props(styles.count)} />}>{value}</Box>
        </Box>
      ))}
    </Box>
  )
}

export function RecentUpdatedSection({ overview }: { overview: Overview }) {
  return (
    <Box render={<section />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.actions)} />}>
          <Heading render={<h2>Recently updated</h2>} />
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
                    <Text variant="label">{entry.title || entry.id}</Text>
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
  )
}

export function RecentPublishedSection({ items }: { items: RecentItem[] }) {
  if (items.length === 0) return null

  return (
    <Box render={<section />}>
      <Stack>
        <Heading render={<h2>Recently published</h2>} />
        <Box render={<ul {...stylex.props(styles.list)} />}>
          {items.map((entry) => (
            <Box key={entry.id} render={<li />}>
              <Link
                href={`/dashboard/content/${entry.typeId}/${entry.id}/edit`}
                {...stylex.props(styles.row)}
              >
                <FileTextIcon aria-hidden size={18} />
                <Box>
                  <Text variant="label">{entry.title || entry.id}</Text>
                  <Text tone="muted" size="small">
                    {entry.plural}
                    {entry.publishedAt ? ` · ${entry.publishedAt}` : ""}
                  </Text>
                </Box>
                <ChevronRightIcon aria-hidden size={16} />
              </Link>
            </Box>
          ))}
        </Box>
      </Stack>
    </Box>
  )
}

export function AssignedReviewsSection({
  reviews,
}: {
  reviews: NonNullable<Overview["assignedReviews"]>
}) {
  if (reviews.length === 0) return null

  return (
    <Box render={<section />}>
      <Stack>
        <Heading render={<h2>Assigned to you</h2>} />
        <Box render={<ul {...stylex.props(styles.list)} />}>
          {reviews.map((review) => (
            <Box key={`${review.documentId}-${review.locale}`} render={<li />}>
              <Link
                href={`/dashboard/content/${review.typeId}/${review.documentId}/edit`}
                {...stylex.props(styles.row)}
              >
                <FileTextIcon aria-hidden size={18} />
                <HStack>
                  <Text variant="label">{review.title}</Text>
                  <Badge variant="outline">{review.stage}</Badge>
                </HStack>
                <ChevronRightIcon aria-hidden size={16} />
              </Link>
            </Box>
          ))}
        </Box>
      </Stack>
    </Box>
  )
}

export function UpcomingReleasesSection({
  releases,
}: {
  releases: NonNullable<Overview["upcomingReleases"]>
}) {
  if (releases.length === 0) return null

  return (
    <Box render={<section />}>
      <Stack>
        <Heading render={<h2>Upcoming releases</h2>} />
        <Box render={<ul {...stylex.props(styles.list)} />}>
          {releases.map((rel) => (
            <Box key={rel.id} render={<li />}>
              <Link href="/dashboard/releases" {...stylex.props(styles.row)}>
                <FileTextIcon aria-hidden size={18} />
                <Box>
                  <Text variant="label">{rel.name}</Text>
                  <Text tone="muted" size="small">
                    {rel.scheduledAt
                      ? `${rel.scheduledAt} (${rel.timezone})`
                      : "Manual release"}
                  </Text>
                </Box>
                <ChevronRightIcon aria-hidden size={16} />
              </Link>
            </Box>
          ))}
        </Box>
      </Stack>
    </Box>
  )
}

export function PersonalLayoutForm({
  order,
  hidden,
}: {
  order: string[]
  hidden: string[]
}) {
  return (
    <Box render={<section {...stylex.props(styles.layoutCard)} />}>
      <Stack>
        <Heading render={<h2>Personal dashboard layout</h2>} />
        <Form action="/dashboard/layout" method="put">
          {({ processing }) => (
            <Stack>
              <Box render={<div {...stylex.props(styles.layoutGrid)} />}>
                <Stack>
                  <Label htmlFor="dash-order">Widget order</Label>
                  <Input
                    id="dash-order"
                    name="widgetOrderCsv"
                    defaultValue={order.join(",")}
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="dash-hidden">Hidden widgets</Label>
                  <Input
                    id="dash-hidden"
                    name="hiddenWidgetsCsv"
                    defaultValue={hidden.join(",")}
                    placeholder="upcoming_releases"
                  />
                </Stack>
              </Box>
              <Box>
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Save personal layout
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function ContentOverview({ overview }: { overview: Overview }) {
  const hiddenList = overview.personalLayout?.hiddenWidgets ?? emptyHidden
  const hidden = new Set(hiddenList)
  const order = overview.personalLayout?.widgetOrder ?? defaultWidgetOrder

  return (
    <Box render={<div {...stylex.props(styles.overview)} />}>
      {!hidden.has("metrics") && <OverviewMetrics overview={overview} />}
      {!hidden.has("recent_updated") && (
        <RecentUpdatedSection overview={overview} />
      )}
      {!hidden.has("recent_published") && (
        <RecentPublishedSection
          items={overview.recentlyPublished ?? emptyRecent}
        />
      )}
      {!hidden.has("assigned_reviews") && (
        <AssignedReviewsSection
          reviews={overview.assignedReviews ?? emptyReviews}
        />
      )}
      {!hidden.has("upcoming_releases") && (
        <UpcomingReleasesSection
          releases={overview.upcomingReleases ?? emptyReleases}
        />
      )}
      <PersonalLayoutForm order={order} hidden={hiddenList} />
    </Box>
  )
}

export { Dashboard as default }

const styles = stylex.create({
  overview: {
    display: "flex",
    flexDirection: "column",
    gap: `calc(${tokens["--spacing"]} * 10)`,
  },
  metrics: {
    display: "grid",
    gridTemplateColumns: {
      default: "repeat(auto-fit, minmax(9rem, 1fr))",
      "@media (max-width: 640px)": "1fr",
    },
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
  },
  layoutCard: {
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: "1.25rem",
  },
  layoutGrid: {
    display: "grid",
    gap: "0.75rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(14rem, 1fr))",
  },
  metric: {
    padding: "clamp(1rem, 2vw, 1.5rem)",
    minHeight: "8rem",
  },
  divider: {
    borderInlineStartWidth: { default: 1, "@media (max-width: 640px)": 0 },
    borderInlineStartStyle: "solid",
    borderInlineStartColor: tokens["--border"],
    borderBlockStartWidth: { default: 0, "@media (max-width: 640px)": 1 },
    borderBlockStartStyle: "solid",
    borderBlockStartColor: tokens["--border"],
  },
  count: {
    fontSize: "1.75rem",
    fontWeight: 500,
    letterSpacing: "-0.04em",
    marginBlockStart: `calc(${tokens["--spacing"]} * 2)`,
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

export function StaffBulkResult() {
  const result = usePage().flash.staffBulkResult

  if (!isString(result)) return null

  return <output>{result}</output>
}
