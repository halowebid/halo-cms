import { Form, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useRef, useState } from "react"

import type { MemberPage } from "@/components/password-members"
import type { RoleSummary } from "@/types/content"

import { RoleActionMatrix } from "@/components/role-action-matrix"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPopup,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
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
  counts,
  standalone = false,
  assignments = emptyAssignments,
  members,
  adminID,
}: {
  roles?: RoleSummary[]
  counts?: Record<string, number>
  standalone?: boolean
  assignments?: RoleAssignment[]
  members?: MemberPage
  adminID?: string
}) {
  const {
    props: { adminPermissions = [], menuManageCMS },
  } = usePage<{ adminPermissions?: string[]; menuManageCMS: boolean }>()

  const canCreate = adminPermissions.includes("roles.create")
  const [generation, setGeneration] = useState(0)
  const resetCreate = useEventCallback(() => setGeneration((n) => n + 1))

  const assignmentCounts = new Map<string, number>()

  for (const assignment of assignments) {
    assignmentCounts.set(
      assignment.roleId,
      (assignmentCounts.get(assignment.roleId) ?? 0) + 1,
    )
  }

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Roles and permissions</h2>} />
        <Text size="small" tone="muted">
          Separate schema design, activation, content editing, and field-level
          access per role.
        </Text>
        {canCreate && (
          <CreateRoleForm key={generation} onCreated={resetCreate} />
        )}
        {roles.length > 0 ? (
          <Stack>
            <Heading render={<h3>Configured roles</h3>} />
            {roles.map((role) => (
              <RoleCard
                key={role.id}
                role={role}
                assignedCount={
                  counts?.[role.id] ?? assignmentCounts.get(role.id) ?? 0
                }
              />
            ))}
          </Stack>
        ) : (
          <Text size="small" tone="muted">
            No custom roles yet.{" "}
            {canCreate && "Create one above to grant scoped staff access."}
          </Text>
        )}
        {!standalone && menuManageCMS && roles.length > 0 && (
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

export function RoleCard({
  role,
  assignedCount,
}: {
  role: RoleSummary
  assignedCount: number
}) {
  const {
    props: { adminPermissions = [], menuManageCMS },
  } = usePage<{ adminPermissions?: string[]; menuManageCMS: boolean }>()

  const protectedRole =
    !menuManageCMS &&
    (assignedCount > 0 ||
      Boolean(role.adminPermissions?.length) ||
      role.contentActions != null)

  const canEdit = !protectedRole && adminPermissions.includes("roles.update")
  const canDelete = !protectedRole && adminPermissions.includes("roles.delete")

  const [editing, setEditing] = useState(false)
  const [confirmingDelete, setConfirmingDelete] = useState(false)

  const openEdit = useEventCallback(() => {
    setEditing((prev) => !prev)
    setConfirmingDelete(false)
  })

  const closeEdit = useEventCallback(() => {
    setEditing(false)
  })

  const changeDelete = useEventCallback((open: boolean) => {
    setConfirmingDelete(open)

    if (open) setEditing(false)
  })

  const cancelDelete = useEventCallback(() => {
    setConfirmingDelete(false)
  })

  return (
    <Box render={<div {...stylex.props(styles.item)} />}>
      <Stack>
        <HStack>
          <Text variant="label">{role.name}</Text>
          <Text size="small" tone="muted">
            {role.key}
          </Text>
          <Badge variant="outline">
            {assignedCount} {assignedCount === 1 ? "user" : "users"}
          </Badge>
          {canEdit && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={openEdit}
            >
              {editing ? "Close edit" : "Edit"}
            </Button>
          )}
          {canDelete && (
            <Dialog open={confirmingDelete} onOpenChange={changeDelete}>
              <DialogTrigger
                render={
                  <Button type="button" size="sm" variant="destructive" />
                }
              >
                Delete
              </DialogTrigger>
              <RoleDeleteConfirm
                assignedCount={assignedCount}
                role={role}
                onCancel={cancelDelete}
              />
            </Dialog>
          )}
        </HStack>
        {role.description && <Text>{role.description}</Text>}
        <RoleCapabilitySummary role={role} />
        {canEdit && editing && <EditRoleForm role={role} onClose={closeEdit} />}
      </Stack>
    </Box>
  )
}

export function RoleCapabilitySummary({ role }: { role: RoleSummary }) {
  return (
    <Stack>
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
        {role.conditionKey && (
          <Badge variant="outline">Condition: {role.conditionKey}</Badge>
        )}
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
      {role.localeRestricted && (
        <Text size="small" tone="muted">
          Locales:{" "}
          {role.allowedLocales && role.allowedLocales.length > 0
            ? role.allowedLocales.join(", ")
            : "none"}
        </Text>
      )}
    </Stack>
  )
}

export function RoleDeleteConfirm({
  role,
  assignedCount,
  onCancel,
}: {
  role: RoleSummary
  assignedCount: number
  onCancel: () => void
}) {
  const cancelButton = useRef<HTMLButtonElement>(null)

  const deleteAction =
    assignedCount > 0
      ? `/dashboard/roles/${role.id}?force=true`
      : `/dashboard/roles/${role.id}`

  return (
    <DialogPopup initialFocus={cancelButton} showCloseButton={false}>
      <Form
        action={deleteAction}
        errorBag={`deleteRole-${role.id}`}
        method="delete"
        onSuccess={onCancel}
      >
        {({ errors, processing }) => (
          <>
            <DialogHeader>
              <DialogTitle>Delete role &ldquo;{role.name}&rdquo;?</DialogTitle>
              <DialogDescription>
                Role key: {role.key}.{" "}
                {assignedCount > 0
                  ? `${assignedCount} assigned user${assignedCount === 1 ? "" : "s"} will be unassigned immediately.`
                  : "No staff members are currently assigned."}
              </DialogDescription>
              {errors.form && (
                <Text role="alert" tone="destructive">
                  {errors.form}
                </Text>
              )}
            </DialogHeader>
            <DialogFooter>
              <Button
                ref={cancelButton}
                type="button"
                size="sm"
                variant="outline"
                disabled={processing}
                onClick={onCancel}
              >
                Cancel
              </Button>
              <Button
                type="submit"
                size="sm"
                variant="destructive"
                disabled={processing}
              >
                {assignedCount > 0
                  ? "Unassign and delete role"
                  : "Confirm delete"}
              </Button>
            </DialogFooter>
          </>
        )}
      </Form>
    </DialogPopup>
  )
}

export function EditRoleForm({
  role,
  onClose,
}: {
  role: RoleSummary
  onClose: () => void
}) {
  const [designTypes, setDesignTypes] = useState(role.designTypes)
  const [activateTypes, setActivateTypes] = useState(role.activateTypes)
  const [manageContent, setManageContent] = useState(role.manageContent)
  const [publishContent, setPublishContent] = useState(role.publishContent)

  const [allowedTypes, setAllowedTypes] = useState(() =>
    role.allowedTypes.join(", "),
  )

  const [deniedFields, setDeniedFields] = useState(() =>
    role.deniedFields.join(", "),
  )

  const [localeRestricted, setLocaleRestricted] = useState(
    role.localeRestricted ?? false,
  )

  const [allowedLocales, setAllowedLocales] = useState(() =>
    (role.allowedLocales ?? []).join(", "),
  )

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

  const handleLocaleRestrictedChange = useEventCallback(
    (checked: boolean | "indeterminate") => {
      setLocaleRestricted(checked === true)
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

  const handleAllowedLocalesChange = useEventCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      setAllowedLocales(event.target.value)
    },
  )

  const prefix = `edit-role-${role.id}`

  return (
    <Form
      action={`/dashboard/roles/${role.id}`}
      errorBag={prefix}
      method="patch"
      onSuccess={onClose}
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
              <Label htmlFor={`${prefix}-name`}>Role name</Label>
              <Input
                id={`${prefix}-name`}
                name="name"
                defaultValue={role.name}
                maxLength={120}
                required
              />
            </Stack>
            <RoleDescription
              id={`${prefix}-description`}
              value={role.description}
              error={errors.description}
            />
            <Stack>
              <Label htmlFor={`${prefix}-key`}>Role key</Label>
              <Input
                id={`${prefix}-key`}
                name="key"
                defaultValue={role.key}
                maxLength={64}
                required
              />
            </Stack>
          </Box>
          <AdminPermissions
            initial={role.adminPermissions}
            actions={role.contentActions}
          />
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
          <input
            type="hidden"
            name="localeRestricted"
            value={localeRestricted ? "true" : "false"}
          />
          <input
            type="hidden"
            name="allowedLocalesJson"
            value={parseCSVList(allowedLocales)}
          />
          <input
            type="hidden"
            name="conditionKey"
            value={role.conditionKey ?? ""}
          />
          <input
            type="hidden"
            name="localeFieldGrantsJson"
            value={JSON.stringify(role.localeFieldGrants ?? [])}
          />
          <HStack>
            <Label htmlFor={`${prefix}-design`}>
              <Checkbox
                id={`${prefix}-design`}
                checked={designTypes}
                onCheckedChange={handleDesignChange}
              />
              Design types
            </Label>
            <Label htmlFor={`${prefix}-activate`}>
              <Checkbox
                id={`${prefix}-activate`}
                checked={activateTypes}
                onCheckedChange={handleActivateChange}
              />
              Activate types
            </Label>
            <Label htmlFor={`${prefix}-content`}>
              <Checkbox
                id={`${prefix}-content`}
                checked={manageContent}
                onCheckedChange={handleManageChange}
              />
              Manage content
            </Label>
            <Label htmlFor={`${prefix}-publish`}>
              <Checkbox
                id={`${prefix}-publish`}
                checked={publishContent}
                onCheckedChange={handlePublishChange}
              />
              Publish
            </Label>
            <Label htmlFor={`${prefix}-locale-restricted`}>
              <Checkbox
                id={`${prefix}-locale-restricted`}
                checked={localeRestricted}
                onCheckedChange={handleLocaleRestrictedChange}
              />
              Restrict locales
            </Label>
          </HStack>
          <Box render={<div {...stylex.props(styles.grid)} />}>
            <Stack>
              <Label htmlFor={`${prefix}-scope`}>Ownership scope</Label>
              <Select
                name="contentScope"
                defaultValue={role.contentScope}
                required
              >
                <SelectTrigger id={`${prefix}-scope`}>
                  <SelectValue />
                </SelectTrigger>
                <SelectPopup>
                  <SelectItem value="own">Own entries only</SelectItem>
                  <SelectItem value="all">All entries</SelectItem>
                </SelectPopup>
              </Select>
            </Stack>
            <Stack>
              <Label htmlFor={`${prefix}-types`}>Allowed types</Label>
              <Input
                id={`${prefix}-types`}
                value={allowedTypes}
                onChange={handleAllowedChange}
              />
            </Stack>
            <Stack>
              <Label htmlFor={`${prefix}-denied`}>Denied fields</Label>
              <Input
                id={`${prefix}-denied`}
                value={deniedFields}
                onChange={handleDeniedChange}
              />
            </Stack>
            <Stack>
              <Label htmlFor={`${prefix}-locales`}>Allowed locales</Label>
              <Input
                id={`${prefix}-locales`}
                value={allowedLocales}
                placeholder="en, id"
                onChange={handleAllowedLocalesChange}
              />
            </Stack>
          </Box>
          <HStack>
            <Button type="submit" size="sm" disabled={processing}>
              Save role
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={processing}
              onClick={onClose}
            >
              Cancel
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
  )
}

export function CreateRoleForm({ onCreated }: { onCreated: () => void }) {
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
      onSuccess={onCreated}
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
            <RoleDescription
              id="role-description"
              value=""
              error={errors.description}
            />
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
          <AdminPermissions />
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

export function RoleDescription({
  id,
  value,
  error,
}: {
  id: string
  value: string
  error?: string
}) {
  return (
    <Stack>
      <Label htmlFor={id}>Description</Label>
      <Input
        id={id}
        name="description"
        defaultValue={value}
        maxLength={500}
        aria-invalid={Boolean(error)}
        aria-describedby={error ? `${id}-error` : undefined}
      />
      {error && (
        <Text role="alert" id={`${id}-error`} tone="destructive">
          {error}
        </Text>
      )}
    </Stack>
  )
}

export function AdminPermissions({
  initial = [],
  actions,
}: {
  initial?: string[]
  actions?: Record<string, string[]> | null
}) {
  const {
    props: { menuManageCMS, adminPermissions = [], roleTypes },
  } = usePage<{
    menuManageCMS: boolean
    adminPermissions?: string[]
    roleTypes?: { key: string; label: string; singleton: boolean }[]
  }>()

  const [selected, setSelected] = useState(initial)

  const toggle = useEventCallback((permission: string, checked: boolean) =>
    setSelected((current) =>
      checked
        ? [...current, permission]
        : current.filter((item) => item !== permission),
    ),
  )

  if (!menuManageCMS) return null

  const grants = new Set(selected)

  return (
    <Stack>
      {roleTypes && (
        <RoleActionMatrix types={roleTypes} initial={actions ?? undefined} />
      )}
      <fieldset>
        <legend>Administration permissions</legend>
        <input
          type="hidden"
          name="adminPermissionsJson"
          value={JSON.stringify(selected)}
        />
        <Stack>
          {adminPermissions.map((permission) => (
            <PermissionCheckbox
              key={permission}
              permission={permission}
              selected={grants.has(permission)}
              toggle={toggle}
            />
          ))}
        </Stack>
      </fieldset>
    </Stack>
  )
}

export function PermissionCheckbox({
  permission,
  selected,
  toggle,
}: {
  permission: string
  selected: boolean
  toggle: (permission: string, checked: boolean) => void
}) {
  const change = useEventCallback((checked: boolean | "indeterminate") =>
    toggle(permission, checked === true),
  )

  return (
    <Label>
      <Checkbox checked={selected} onCheckedChange={change} />
      {permission.replace(".", ": ")}
    </Label>
  )
}
