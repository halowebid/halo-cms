import { Form, Link } from "@inertiajs/react"

import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

interface OIDCMember {
  id: string
  status: "active" | "in_trash" | "pending"
}

export interface OIDCMemberPage {
  data: OIDCMember[]
  current_page: number
  last_page: number
}

export function OIDCMembers({ members }: { members: OIDCMemberPage }) {
  return (
    <Stack>
      <Text>
        Confirm the request reference with the person before you grant access.
        Approval lets them open Overview and their own Account page.
      </Text>
      {members.data.length === 0 && (
        <Text tone="muted">No access requests yet.</Text>
      )}
      {members.data.map((member) => (
        <OIDCMemberRow key={member.id} member={member} />
      ))}
      <HStack>
        {members.current_page > 1 && (
          <Button
            render={
              <Link
                href={`/dashboard/users?page=${members.current_page - 1}`}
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
                href={`/dashboard/users?page=${members.current_page + 1}`}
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

const labels = {
  active: "Approved",
  in_trash: "Access revoked",
  pending: "Pending approval",
}

export function OIDCMemberRow({ member }: { member: OIDCMember }) {
  return (
    <Stack>
      <Heading render={<h2>Access request</h2>} />
      <Text>Reference: {member.id}</Text>
      <Text>{labels[member.status]}</Text>
      {member.status !== "active" && (
        <OIDCMemberAction
          id={member.id}
          status="active"
          label="Approve access"
        />
      )}
      {member.status !== "in_trash" && (
        <OIDCMemberAction
          id={member.id}
          status="in_trash"
          label={
            member.status === "active" ? "Revoke access" : "Decline request"
          }
        />
      )}
    </Stack>
  )
}

export function OIDCMemberAction({
  id,
  label,
  status,
}: {
  id: string
  label: string
  status: string
}) {
  return (
    <Form
      action={`/dashboard/users/requests/${id}`}
      method="post"
      errorBag={id}
    >
      {({ errors, processing }) => (
        <Stack>
          <input type="hidden" name="status" value={status} />
          {errors.status && (
            <Text role="alert" tone="destructive">
              {errors.status}
            </Text>
          )}
          <HStack>
            <Button
              aria-label={`${label} for ${id}`}
              type="submit"
              disabled={processing}
              variant={status === "active" ? "default" : "outline"}
            >
              {label}
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
  )
}
