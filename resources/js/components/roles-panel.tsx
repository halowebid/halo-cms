import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { MemberPage } from "@/components/password-members"
import type { RoleSummary } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

export interface RoleAssignment {
  id: string
  subject: string
  roleId: string
}

export interface RoleSubjectOption {
  id: string
  label: string
}

const emptyRoles: RoleSummary[] = []

const emptyAssignments: RoleAssignment[] = []

const emptySubjects: RoleSubjectOption[] = []

function parseCSVList(raw: string): string {
  const items = raw
    .split(",")
    .map((part) => part.trim())
    .filter((part) => part.length > 0)

  return JSON.stringify(items)
}

export function RolesPanel({
  roles = emptyRoles,
  assignments = emptyAssignments,
  members,
  adminID,
}: {
  roles?: RoleSummary[]
  assignments?: RoleAssignment[]
  members?: MemberPage
  adminID?: string
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Roles and permissions</h2>} />
        <Text size="small" tone="muted">
          Separate schema design, activation, content editing, and field-level
          access per role.
        </Text>
        <CreateRoleForm />
        {roles.length > 0 ? (
          <Stack>
            <Heading render={<h3>Configured roles</h3>} />
            {roles.map((role) => (
              <RoleCard key={role.id} role={role} />
            ))}
          </Stack>
        ) : (
          <Text size="small" tone="muted">
            No custom roles yet. Create one above to grant scoped staff access.
          </Text>
        )}
        {roles.length > 0 && (
          <RoleAssignmentsSection
            adminID={adminID}
            assignments={assignments}
            members={members}
            roles={roles}
          />
        )}
      </Stack>
    </Box>
  )
}

export function RoleCard({ role }: { role: RoleSummary }) {
  return (
    <Box render={<div {...stylex.props(styles.item)} />}>
      <Stack>
        <HStack>
          <Text variant="label">{role.name}</Text>
          <Text size="small" tone="muted">
            {role.key}
          </Text>
        </HStack>
        <HStack>
          {role.designTypes && <Badge variant="secondary">Design types</Badge>}
          {role.activateTypes && (
            <Badge variant="secondary">Activate types</Badge>
          )}
          {role.manageContent && (
            <Badge variant="secondary">
              Content: {role.contentScope === "all" ? "all" : "own"}
            </Badge>
          )}
          {role.publishContent && <Badge variant="secondary">Publish</Badge>}
        </HStack>
        {role.allowedTypes.length > 0 && (
          <Text size="small" tone="muted">
            Types: {role.allowedTypes.join(", ")}
          </Text>
        )}
        {role.deniedFields.length > 0 && (
          <Text size="small" tone="muted">
            Hidden fields: {role.deniedFields.join(", ")}
          </Text>
        )}
      </Stack>
    </Box>
  )
}

export function CreateRoleForm() {
  const [designTypes, setDesignTypes] = useState(false)
  const [activateTypes, setActivateTypes] = useState(false)
  const [manageContent, setManageContent] = useState(true)
  const [publishContent, setPublishContent] = useState(false)
  const [allowedTypes, setAllowedTypes] = useState("")
  const [deniedFields, setDeniedFields] = useState("")

  const handleDesignChange = useEventCallback(
    (checked: boolean | "indeterminate") => {
      setDesignTypes(checked === true)
    },
  )

  const handleActivateChange = useEventCallback(
    (checked: boolean | "indeterminate") => {
      setActivateTypes(checked === true)
    },
  )

  const handleManageChange = useEventCallback(
    (checked: boolean | "indeterminate") => {
      setManageContent(checked === true)
    },
  )

  const handlePublishChange = useEventCallback(
    (checked: boolean | "indeterminate") => {
      setPublishContent(checked === true)
    },
  )

  const handleAllowedChange = useEventCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      setAllowedTypes(event.target.value)
    },
  )

  const handleDeniedChange = useEventCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      setDeniedFields(event.target.value)
    },
  )

  return (
    <Form
      action="/dashboard/roles"
      errorBag="createRole"
      method="post"
      resetOnSuccess
    >
      {({ errors, processing }) => (
        <Stack>
          <Heading render={<h3>Create role</h3>} />
          {errors.form && (
            <Text role="alert" tone="destructive">
              {errors.form}
            </Text>
          )}
          <Box render={<div {...stylex.props(styles.grid)} />}>
            <Stack>
              <Label htmlFor="role-name">Role name</Label>
              <Input id="role-name" name="name" maxLength={120} required />
            </Stack>
            <Stack>
              <Label htmlFor="role-key">Role key</Label>
              <Input
                id="role-key"
                name="key"
                maxLength={64}
                placeholder="editor"
                required
              />
            </Stack>
          </Box>
          <input
            type="hidden"
            name="designTypes"
            value={designTypes ? "true" : "false"}
          />
          <input
            type="hidden"
            name="activateTypes"
            value={activateTypes ? "true" : "false"}
          />
          <input
            type="hidden"
            name="manageContent"
            value={manageContent ? "true" : "false"}
          />
          <input
            type="hidden"
            name="publishContent"
            value={publishContent ? "true" : "false"}
          />
          <input
            type="hidden"
            name="allowedTypesJson"
            value={parseCSVList(allowedTypes)}
          />
          <input
            type="hidden"
            name="deniedFieldsJson"
            value={parseCSVList(deniedFields)}
          />
          <HStack>
            <Label htmlFor="role-design">
              <Checkbox
                id="role-design"
                checked={designTypes}
                onCheckedChange={handleDesignChange}
              />
              Design post types
            </Label>
            <Label htmlFor="role-activate">
              <Checkbox
                id="role-activate"
                checked={activateTypes}
                onCheckedChange={handleActivateChange}
              />
              Activate post types
            </Label>
            <Label htmlFor="role-content">
              <Checkbox
                id="role-content"
                checked={manageContent}
                onCheckedChange={handleManageChange}
              />
              Manage content
            </Label>
            <Label htmlFor="role-publish">
              <Checkbox
                id="role-publish"
                checked={publishContent}
                onCheckedChange={handlePublishChange}
              />
              Publish content
            </Label>
          </HStack>
          <Box render={<div {...stylex.props(styles.grid)} />}>
            <Stack>
              <Label htmlFor="role-scope">Content ownership scope</Label>
              <Select name="contentScope" defaultValue="own" required>
                <SelectTrigger id="role-scope">
                  <SelectValue />
                </SelectTrigger>
                <SelectPopup>
                  <SelectItem value="own">Own entries only</SelectItem>
                  <SelectItem value="all">All entries</SelectItem>
                </SelectPopup>
              </Select>
            </Stack>
            <Stack>
              <Label htmlFor="role-types">Allowed type keys (optional)</Label>
              <Input
                id="role-types"
                value={allowedTypes}
                placeholder="articles, faqs"
                onChange={handleAllowedChange}
              />
            </Stack>
            <Stack>
              <Label htmlFor="role-denied">
                Denied fields (type.field, optional)
              </Label>
              <Input
                id="role-denied"
                value={deniedFields}
                placeholder="articles.internal_notes"
                onChange={handleDeniedChange}
              />
            </Stack>
          </Box>
          <HStack>
            <Button type="submit" disabled={processing} variant="outline">
              Create role
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
  )
}

export function RoleAssignmentsSection({
  roles,
  assignments,
  members,
  adminID,
}: {
  roles: RoleSummary[]
  assignments: RoleAssignment[]
  members?: MemberPage
  adminID?: string
}) {
  const subjects: RoleSubjectOption[] = members
    ? members.data
        .filter((member) => member.id !== adminID)
        .map((member) => ({
          id: member.id,
          label: `${member.name} (${member.email})`,
        }))
    : emptySubjects

  const roleById = new Map(roles.map((role) => [role.id, role]))
  const subjectById = new Map(subjects.map((item) => [item.id, item.label]))

  return (
    <Stack>
      <Heading render={<h3>Role assignments</h3>} />
      <Form
        action="/dashboard/roles/assignments"
        errorBag="assignRole"
        method="post"
        resetOnSuccess
      >
        {({ errors, processing }) => (
          <Stack>
            {errors.form && (
              <Text role="alert" tone="destructive">
                {errors.form}
              </Text>
            )}
            <Box render={<div {...stylex.props(styles.grid)} />}>
              <Stack>
                <Label htmlFor="assign-subject">User ID or subject</Label>
                <Input
                  id="assign-subject"
                  name="subject"
                  list="role-subject-options"
                  maxLength={128}
                  required
                />
                {subjects.length > 0 && (
                  <datalist id="role-subject-options">
                    {subjects.map((subject) => (
                      <option key={subject.id} value={subject.id}>
                        {subject.label}
                      </option>
                    ))}
                  </datalist>
                )}
              </Stack>
              <Stack>
                <Label htmlFor="assign-role">Role</Label>
                <Select
                  name="roleId"
                  defaultValue={roles[0]?.id ?? ""}
                  required
                >
                  <SelectTrigger id="assign-role">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectPopup>
                    {roles.map((role) => (
                      <SelectItem key={role.id} value={role.id}>
                        {role.name}
                      </SelectItem>
                    ))}
                  </SelectPopup>
                </Select>
              </Stack>
            </Box>
            <HStack>
              <Button type="submit" disabled={processing} variant="outline">
                Assign role
              </Button>
            </HStack>
          </Stack>
        )}
      </Form>
      {assignments.map((assignment) => (
        <Box
          key={assignment.id}
          render={<div {...stylex.props(styles.item)} />}
        >
          <HStack>
            <Stack>
              <Text variant="label">
                {subjectById.get(assignment.subject) ?? assignment.subject}
              </Text>
              <Text size="small" tone="muted">
                {roleById.get(assignment.roleId)?.name ?? assignment.roleId}
              </Text>
            </Stack>
            <Form
              action={`/dashboard/roles/assignments/${assignment.id}`}
              method="delete"
            >
              {({ processing }) => (
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Revoke
                </Button>
              )}
            </Form>
          </HStack>
        </Box>
      ))}
    </Stack>
  )
}

const styles = stylex.create({
  card: {
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
    padding: "clamp(1rem,2vw,1.5rem)",
  },
  item: {
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
  grid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 14rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
})
