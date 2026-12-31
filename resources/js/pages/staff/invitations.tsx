import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { StaffInvitation } from "@/types/content"

import { FormErrors } from "@/components/content-page"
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
import { tokens } from "@/styles/tokens.stylex"

interface RoleOption {
  id: string
  name: string
  key: string
}

interface StaffInvitationsProps {
  invitations: StaffInvitation[]
  roles: RoleOption[]
}

export function StaffInvitationsIndex({
  invitations,
  roles,
}: StaffInvitationsProps) {
  return (
    <Workspace title="Staff invitations">
      <Stack>
        <Text tone="muted">
          Invite new staff members with single-use hashed invitation tokens and
          optional initial role assignment.
        </Text>
        <CreateInvitationPanel roles={roles} />
        <InvitationListPanel invitations={invitations} />
      </Stack>
    </Workspace>
  )
}

export function CreateInvitationPanel({ roles }: { roles: RoleOption[] }) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Invite staff member</h2>} />
        <Form action="/dashboard/users/invitations" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="invite-name">Full name</Label>
                  <Input
                    id="invite-name"
                    name="name"
                    placeholder="Jordan Lee"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="invite-email">Email address</Label>
                  <Input
                    id="invite-email"
                    name="email"
                    type="email"
                    placeholder="jordan@example.com"
                    required
                  />
                </Stack>
                {roles.length > 0 ? (
                  <Stack>
                    <Label htmlFor="invite-role">Initial role (optional)</Label>
                    <Input
                      id="invite-role"
                      name="roleId"
                      placeholder={roles[0]?.id ?? ""}
                    />
                  </Stack>
                ) : null}
              </Box>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Send invitation
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function InvitationListPanel({
  invitations,
}: {
  invitations: StaffInvitation[]
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Sent invitations</h2>} />
        {invitations.length === 0 ? (
          <Text tone="muted">No invitations sent yet.</Text>
        ) : (
          invitations.map((inv) => <InvitationRow key={inv.id} inv={inv} />)
        )}
      </Stack>
    </Box>
  )
}

export function InvitationRow({ inv }: { inv: StaffInvitation }) {
  return (
    <Box render={<div {...stylex.props(styles.row)} />}>
      <Stack>
        <HStack>
          <Text>{inv.name}</Text>
          <Badge variant="outline">{inv.email}</Badge>
          {inv.usedAt ? (
            <Badge>Accepted</Badge>
          ) : (
            <Badge variant="outline">Pending</Badge>
          )}
        </HStack>
        <Text size="small" tone="muted">
          Expires {inv.expiresAt}
          {inv.usedAt ? ` · Accepted ${inv.usedAt}` : ""}
        </Text>
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  card: {
    backgroundColor: tokens["--card"],
    borderColor: tokens["--card-border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1.25rem",
  },
  grid: {
    display: "grid",
    gap: "0.75rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(14rem, 1fr))",
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "space-between",
    alignItems: "center",
    gap: "0.75rem",
    paddingTop: "0.75rem",
    paddingBottom: "0.75rem",
    borderTopWidth: 1,
    borderTopStyle: "solid",
    borderTopColor: tokens["--border"],
  },
})

export { StaffInvitationsIndex as default }
