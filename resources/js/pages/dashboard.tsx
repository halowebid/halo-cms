import { Link } from "@inertiajs/react"
import { PlusIcon, LayersIcon } from "lucide-react"

import { type OIDCMemberPage, OIDCMembers } from "@/components/oidc-members"
import { type MemberPage, PasswordMembers } from "@/components/password-members"
import {
  SiteSettingsForm,
  type SiteSettings,
} from "@/components/site-settings-form"
import { Button } from "@/components/ui/button"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"

const sections = { overview: "Overview", settings: "Settings", users: "Users" }

interface DashboardProps {
  section: keyof typeof sections
  menuManageCMS: boolean
  members?: MemberPage
  oidcMembers?: OIDCMemberPage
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
  appURL,
  site,
  siteStatus,
  members,
  adminID,
  oidcMembers,
}: DashboardProps) {
  if (section === "settings" && site && appURL) {
    return <SiteSettingsForm appURL={appURL} site={site} status={siteStatus} />
  }

  if (section === "users" && members && adminID) {
    return <PasswordMembers members={members} adminID={adminID} />
  }

  if (section === "users" && oidcMembers) {
    return <OIDCMembers members={oidcMembers} />
  }

  if (section !== "overview")
    return (
      <Text tone="muted">
        {section === "users"
          ? "User management requires authentication."
          : "Site settings are read-only when authentication is off."}
      </Text>
    )

  if (!menuManageCMS) return <Text tone="muted">Your CMS is ready.</Text>

  return (
    <Stack>
      <Text tone="muted">
        Open a collection from the sidebar to work on drafts, or create a post
        type to define a new form.
      </Text>
      <Stack>
        <Button render={<Link href="/dashboard/post-types/create" />}>
          <PlusIcon aria-hidden size={16} />
          New post type
        </Button>
        <Button
          variant="outline"
          render={<Link href="/dashboard/post-types" />}
        >
          <LayersIcon aria-hidden size={16} />
          Manage post types
        </Button>
      </Stack>
    </Stack>
  )
}

export { Dashboard as default }
