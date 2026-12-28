import { Form, Link } from "@inertiajs/react"

import { InstallationField } from "@/components/installation-layout"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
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

const usersPath = "/dashboard/users"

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

export function PasswordMembers({
  members,
  adminID,
}: {
  members: MemberPage
  adminID: string
}) {
  return (
    <Stack>
      <NewPasswordMember />
      <Heading render={<h2>Existing users</h2>} />
      {members.data.map((member) => (
        <PasswordMemberRow
          admin={member.id === adminID}
          key={member.id}
          member={member}
        />
      ))}
      <HStack>
        {members.current_page > 1 && (
          <Button
            render={
              <Link href={`${usersPath}?page=${members.current_page - 1}`} />
            }
            variant="outline"
          >
            Previous
          </Button>
        )}
        {members.current_page < members.last_page && (
          <Button
            render={
              <Link href={`${usersPath}?page=${members.current_page + 1}`} />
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

export function NewPasswordMember() {
  return (
    <Form action={usersPath} errorBag="createUser" method="post" resetOnSuccess>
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

export function PasswordMemberRow({
  admin,
  member,
}: {
  admin: boolean
  member: Member
}) {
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

  return (
    <Form
      action={`${usersPath}/${member.id}`}
      errorBag={statusID}
      method="post"
    >
      {({ errors, processing }) => (
        <Stack>
          <Heading render={<h3>{member.name}</h3>} />
          <Text tone="muted">{member.email}</Text>
          <InstallationField
            label="Name"
            name="name"
            defaultValue={member.name}
            maxLength={255}
            error={errors.name}
            required
          />
          <Label htmlFor={statusID}>Access</Label>
          <Select name="status" defaultValue={member.status} required>
            <SelectTrigger id={statusID}>
              <SelectValue />
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="active">Active</SelectItem>
              <SelectItem value="in_trash">Deactivated</SelectItem>
            </SelectPopup>
          </Select>
          {errors.status && (
            <Text role="alert" tone="destructive">
              {errors.status}
            </Text>
          )}
          <HStack>
            <Button type="submit" disabled={processing} variant="outline">
              Save user
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
  )
}
