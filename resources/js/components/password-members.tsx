import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { RoleSummary } from "@/types/content"

import { InstallationField } from "@/components/installation-layout"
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

const emptyRoles: RoleSummary[] = []

const usersPath = "/dashboard/users"

const bulkUsersPath = "/dashboard/users/bulk"

type BulkAction = "deactivate" | "activate" | "delete" | null

interface Member {
  id: string
  name: string
  email: string
  status: "active" | "in_trash" | null
}

export interface MemberPage {
  data: Member[]
  current_page: number
  last_page: number
}

const staffStatusLabels = {
  "": "All statuses",
  active: "Active",
  in_trash: "Inactive",
}

const staffSortLabels = {
  email_asc: "Email (A-Z)",
  email_desc: "Email (Z-A)",
  name_asc: "Name (A-Z)",
  name_desc: "Name (Z-A)",
}

function buildStaffURL(
  page: number,
  search: string,
  status: string,
  role: string,
  sort: string,
): string {
  const params = new URLSearchParams()

  if (search) params.set("search", search)

  if (status) params.set("status", status)

  if (role) params.set("role", role)

  if (sort && sort !== "email_asc") params.set("sort", sort)

  if (page > 1) params.set("page", String(page))

  const qs = params.toString()

  return qs ? `${usersPath}?${qs}` : usersPath
}

export function StaffFilterBar({
  search,
  status,
  role,
  roles,
  sort,
}: {
  search: string
  status: string
  role: string
  roles: RoleSummary[]
  sort: string
}) {
  const hasFilters =
    search !== "" || status !== "" || role !== "" || sort !== "email_asc"

  const unknownRole = role !== "" && !roles.some((item) => item.id === role)

  function roleLabel(value: string | null) {
    if (!value) return "All roles"

    return roles.find((item) => item.id === value)?.name ?? "Unknown role"
  }

  return (
    <Form action={usersPath} method="get">
      {({ processing }) => (
        <HStack>
          <Input
            key={search}
            type="search"
            name="search"
            aria-label="Search staff by name or email"
            placeholder="Search name or email"
            defaultValue={search}
          />
          <Select
            key={`status-${status}`}
            defaultValue={status}
            items={staffStatusLabels}
            name="status"
          >
            <SelectTrigger aria-label="Filter staff by status">
              <SelectValue />
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="">All statuses</SelectItem>
              <SelectItem value="active">Active</SelectItem>
              <SelectItem value="in_trash">Inactive</SelectItem>
            </SelectPopup>
          </Select>
          <Select key={`role-${role}`} defaultValue={role} name="role">
            <SelectTrigger aria-label="Filter staff by role">
              <SelectValue>{roleLabel}</SelectValue>
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="">All roles</SelectItem>
              {unknownRole && (
                <SelectItem value={role}>Unknown role</SelectItem>
              )}
              {roles.map((item) => (
                <SelectItem key={item.id} value={item.id}>
                  {item.name}
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
          <Select
            key={`sort-${sort}`}
            defaultValue={sort}
            items={staffSortLabels}
            name="sort"
          >
            <SelectTrigger aria-label="Sort staff list">
              <SelectValue />
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="email_asc">Email (A-Z)</SelectItem>
              <SelectItem value="email_desc">Email (Z-A)</SelectItem>
              <SelectItem value="name_asc">Name (A-Z)</SelectItem>
              <SelectItem value="name_desc">Name (Z-A)</SelectItem>
            </SelectPopup>
          </Select>
          <Button type="submit" variant="outline" disabled={processing}>
            Apply
          </Button>
          {hasFilters && (
            <Button variant="ghost" render={<Link href={usersPath} />}>
              Clear
            </Button>
          )}
        </HStack>
      )}
    </Form>
  )
}

export function PasswordMembers({
  members,
  adminID,
  search = "",
  status = "",
  role = "",
  roles = emptyRoles,
  sort = "email_asc",
}: {
  members: MemberPage
  adminID: string
  search?: string
  status?: string
  role?: string
  roles?: RoleSummary[]
  sort?: string
}) {
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [pendingAction, setPendingAction] = useState<BulkAction>(null)

  const eligibleIds = members.data
    .filter((member) => member.id !== adminID && member.status !== null)
    .map((member) => member.id)

  const eligibleSet = new Set(eligibleIds)
  const selectedSet = new Set(selectedIds.filter((id) => eligibleSet.has(id)))
  const selectedCsv = [...selectedSet].join(",")

  const allEligibleSelected =
    eligibleIds.length > 0 && selectedSet.size === eligibleIds.length

  const toggleMember = useEventCallback((id: string, checked: boolean) => {
    setSelectedIds((prev) =>
      checked
        ? prev.includes(id)
          ? prev
          : [...prev, id]
        : prev.filter((item) => item !== id),
    )
    setPendingAction(null)
  })

  const toggleAllEligible = useEventCallback(
    (checked: boolean | "indeterminate") => {
      setSelectedIds(checked === true ? eligibleIds : [])
      setPendingAction(null)
    },
  )

  const clearSelection = useEventCallback(() => {
    setSelectedIds([])
    setPendingAction(null)
  })

  const requestDeactivate = useEventCallback(() => {
    setPendingAction("deactivate")
  })

  const requestActivate = useEventCallback(() => {
    setPendingAction("activate")
  })

  const requestDelete = useEventCallback(() => {
    setPendingAction("delete")
  })

  const cancelPendingAction = useEventCallback(() => {
    setPendingAction(null)
  })

  return (
    <Stack>
      <NewPasswordMember roles={roles} />
      <StaffFilterBar
        search={search}
        status={status}
        role={role}
        roles={roles}
        sort={sort}
      />
      <HStack>
        <Heading render={<h2>Existing users</h2>} />
        {eligibleIds.length > 0 && (
          <Label htmlFor="select-all-staff">
            <Checkbox
              id="select-all-staff"
              checked={allEligibleSelected}
              onCheckedChange={toggleAllEligible}
            />
            Select all on page ({eligibleIds.length})
          </Label>
        )}
      </HStack>
      {selectedSet.size > 0 && (
        <BulkStaffActionBar
          pendingAction={pendingAction}
          selectedCount={selectedSet.size}
          selectedCsv={selectedCsv}
          onCancel={cancelPendingAction}
          onClear={clearSelection}
          onRequestActivate={requestActivate}
          onRequestDeactivate={requestDeactivate}
          onRequestDelete={requestDelete}
        />
      )}
      {members.data.map((member) => (
        <PasswordMemberRow
          admin={member.id === adminID}
          key={member.id}
          member={member}
          selected={selectedSet.has(member.id)}
          onToggleSelect={toggleMember}
        />
      ))}
      <HStack>
        {members.current_page > 1 && (
          <Button
            render={
              <Link
                href={buildStaffURL(
                  members.current_page - 1,
                  search,
                  status,
                  role,
                  sort,
                )}
              />
            }
            variant="outline"
          >
            Previous
          </Button>
        )}
        {members.current_page < members.last_page && (
          <Button
            render={
              <Link
                href={buildStaffURL(
                  members.current_page + 1,
                  search,
                  status,
                  role,
                  sort,
                )}
              />
            }
            variant="outline"
          >
            Next
          </Button>
        )}
      </HStack>
    </Stack>
  )
}

export function BulkStaffActionBar({
  selectedCount,
  selectedCsv,
  pendingAction,
  onRequestDeactivate,
  onRequestActivate,
  onRequestDelete,
  onCancel,
  onClear,
}: {
  selectedCount: number
  selectedCsv: string
  pendingAction: BulkAction
  onRequestDeactivate: () => void
  onRequestActivate: () => void
  onRequestDelete: () => void
  onCancel: () => void
  onClear: () => void
}) {
  const count = selectedCount

  const actionLabel =
    pendingAction === "delete"
      ? "permanently delete"
      : pendingAction === "deactivate"
        ? "deactivate"
        : "reactivate"

  return (
    <Box render={<div {...stylex.props(bulkStyles.bar)} />}>
      <Stack>
        <HStack>
          <Badge variant="secondary">{count} selected</Badge>
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={onRequestDeactivate}
          >
            Deactivate selected
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={onRequestActivate}
          >
            Activate selected
          </Button>
          <Button
            type="button"
            size="sm"
            variant="destructive"
            onClick={onRequestDelete}
          >
            Delete selected
          </Button>
          <Button type="button" size="sm" variant="ghost" onClick={onClear}>
            Clear
          </Button>
        </HStack>
        {pendingAction !== null && (
          <Form
            action={bulkUsersPath}
            errorBag="bulkUsers"
            method="post"
            onSuccess={onClear}
          >
            {({ processing }) => (
              <Stack>
                <input type="hidden" name="action" value={pendingAction} />
                <input type="hidden" name="userIdsCsv" value={selectedCsv} />
                <Text size="small">
                  Confirm: {actionLabel} {count} eligible staff account
                  {count === 1 ? "" : "s"}? Protected administrators and your
                  own account are never affected.
                </Text>
                <HStack>
                  <Button
                    type="submit"
                    size="sm"
                    variant={
                      pendingAction === "delete" ? "destructive" : "default"
                    }
                    disabled={processing}
                  >
                    Confirm {pendingAction}
                  </Button>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={processing}
                    onClick={onCancel}
                  >
                    Cancel
                  </Button>
                </HStack>
              </Stack>
            )}
          </Form>
        )}
      </Stack>
    </Box>
  )
}

export function NewPasswordMember({ roles }: { roles: RoleSummary[] }) {
  const [roleId, setRoleId] = useState<string | null>("")

  const resetRole = useEventCallback(() => setRoleId(""))

  return (
    <Form
      action={usersPath}
      errorBag="createUser"
      method="post"
      resetOnSuccess
      onSuccess={resetRole}
    >
      {({ errors, processing }) => (
        <Stack>
          <Heading render={<h2>Add user</h2>} />
          <InstallationField
            label="Name"
            name="name"
            maxLength={255}
            error={errors.name}
            required
          />
          <InstallationField
            label="Email"
            name="email"
            type="email"
            maxLength={255}
            error={errors.email}
            required
          />
          <InstallationField
            label="Password"
            name="password"
            type="password"
            autoComplete="new-password"
            minLength={12}
            error={errors.password}
            required
          />
          <Text size="small" tone="muted">
            Use at least 12 characters. Give the password to the user through a
            secure channel.
          </Text>
          {roles.length > 0 && (
            <>
              <Label htmlFor="create-user-role">Initial role</Label>
              <Select name="roleId" value={roleId} onValueChange={setRoleId}>
                <SelectTrigger
                  id="create-user-role"
                  aria-invalid={Boolean(errors.roleId)}
                  aria-describedby={
                    errors.roleId ? "create-user-role-error" : undefined
                  }
                >
                  <SelectValue>
                    {roles.find((role) => role.id === roleId)?.name ??
                      "No role"}
                  </SelectValue>
                </SelectTrigger>
                <SelectPopup>
                  <SelectItem value="">No role</SelectItem>
                  {roles.map((role) => (
                    <SelectItem key={role.id} value={role.id}>
                      {role.name}
                    </SelectItem>
                  ))}
                </SelectPopup>
              </Select>
            </>
          )}
          {errors.roleId && (
            <Text id="create-user-role-error" role="alert" tone="destructive">
              {errors.roleId}
            </Text>
          )}
          <HStack>
            <Button type="submit" disabled={processing}>
              Create user
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
  )
}

const accessLabels = { active: "Active", in_trash: "Deactivated" }

export function PasswordMemberRow({
  admin,
  member,
  selected,
  onToggleSelect,
}: {
  admin: boolean
  member: Member
  selected: boolean
  onToggleSelect: (id: string, checked: boolean) => void
}) {
  const [resetCount, setResetCount] = useState(0)

  const cancelEdit = useEventCallback(() => setResetCount((count) => count + 1))

  const handleSelectChange = useEventCallback(
    (checked: boolean | "indeterminate") => {
      onToggleSelect(member.id, checked === true)
    },
  )

  if (admin || !member.status) {
    return (
      <Stack>
        <Heading render={<h3>{member.name}</h3>} />
        <Text tone="muted">{member.email}</Text>
        <Text>{admin ? "First administrator" : "No CMS access"}</Text>
      </Stack>
    )
  }

  const statusID = `status-${member.id}`
  const selectID = `select-member-${member.id}`

  return (
    <Form
      key={resetCount}
      action={`${usersPath}/${member.id}`}
      errorBag={statusID}
      method="post"
    >
      {({ errors, processing }) => (
        <Stack>
          <HStack>
            <Label htmlFor={selectID}>
              <Checkbox
                id={selectID}
                checked={selected}
                onCheckedChange={handleSelectChange}
              />
              Select
            </Label>
            <Heading render={<h3>{member.name}</h3>} />
          </HStack>
          <Text tone="muted">{member.email}</Text>
          <InstallationField
            label="Name"
            name="name"
            id={`member-name-${member.id}`}
            defaultValue={member.name}
            maxLength={255}
            error={errors.name}
            required
          />
          <Label htmlFor={statusID}>Access</Label>
          <Select
            name="status"
            items={accessLabels}
            defaultValue={member.status}
            required
          >
            <SelectTrigger
              id={statusID}
              aria-invalid={Boolean(errors.status)}
              aria-describedby={errors.status ? `${statusID}-error` : undefined}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="active">Active</SelectItem>
              <SelectItem value="in_trash">Deactivated</SelectItem>
            </SelectPopup>
          </Select>
          {errors.status && (
            <Text id={`${statusID}-error`} role="alert" tone="destructive">
              {errors.status}
            </Text>
          )}
          <HStack>
            <Button type="submit" disabled={processing} variant="outline">
              Save user
            </Button>
            <Button
              type="button"
              variant="ghost"
              disabled={processing}
              onClick={cancelEdit}
            >
              Cancel
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
  )
}

const bulkStyles = stylex.create({
  bar: {
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    backgroundColor: tokens["--card"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
})
