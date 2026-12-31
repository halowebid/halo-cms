import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { Release, ReleaseItem } from "@/types/content"

import { FormErrors } from "@/components/content-page"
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
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

const modeOptions = {
  all_required: "All required (atomic)",
  allow_partial: "Allow partial",
}

function statusVariant(
  status: Release["status"],
): "default" | "secondary" | "destructive" | "outline" {
  if (status === "done") return "default"

  if (status === "failed") return "destructive"

  if (status === "partial") return "outline"

  return "secondary"
}

function releaseSummaryLine(release: Release): string {
  const schedule = release.scheduledAt
    ? `Scheduled: ${release.scheduledAt} (${release.timezone})`
    : `Manual release (${release.timezone})`

  const grouped = release.groupNotifications ? " · Grouped webhooks" : ""

  const counts =
    release.status === "pending"
      ? ""
      : ` · Published: ${release.publishedCount}, Unpublished: ${release.unpublishedCount}, Skipped: ${release.skippedCount}`

  return `${schedule}${grouped}${counts}`
}

export function ReleasesIndex({
  releases,
  canPublish,
}: {
  releases: Release[]
  canPublish: boolean
}) {
  return (
    <Workspace title="Releases">
      <Stack>
        <Text tone="muted">
          Group publish and unpublish actions across types and locales, bind
          them to explicit timezones and pinned revisions, and execute them
          together.
        </Text>
        <CreateReleasePanel />
        {releases.length === 0 ? (
          <Box render={<section {...stylex.props(styles.card)} />}>
            <Text size="small" tone="muted">
              No releases created yet. Create a pending release, then add
              entries from their editor pages.
            </Text>
          </Box>
        ) : (
          releases.map((release) => (
            <ReleaseCard
              key={release.id}
              canPublish={canPublish}
              release={release}
            />
          ))
        )}
      </Stack>
    </Workspace>
  )
}

export function CreateReleasePanel() {
  const [mode, setMode] = useState("all_required")
  const [groupNotifications, setGroupNotifications] = useState(false)

  const handleModeChange = useEventCallback((value: string | null) => {
    setMode(value ?? "all_required")
  })

  const handleGroupChange = useEventCallback((checked: boolean) => {
    setGroupNotifications(checked)
  })

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>New release</h2>} />
        <Form action="/dashboard/releases" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="release-name">Release name</Label>
                  <Input
                    id="release-name"
                    name="name"
                    placeholder="Spring launch"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="release-mode">Execution mode</Label>
                  <Select
                    items={modeOptions}
                    name="mode"
                    value={mode}
                    onValueChange={handleModeChange}
                  >
                    <SelectTrigger id="release-mode">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectPopup>
                      <SelectItem value="all_required">
                        All required (atomic)
                      </SelectItem>
                      <SelectItem value="allow_partial">
                        Allow partial
                      </SelectItem>
                    </SelectPopup>
                  </Select>
                </Stack>
                <Stack>
                  <Label htmlFor="release-scheduled">
                    Scheduled time (optional)
                  </Label>
                  <Input
                    id="release-scheduled"
                    name="scheduledAt"
                    type="datetime-local"
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="release-timezone">Timezone (IANA)</Label>
                  <Input
                    id="release-timezone"
                    name="timezone"
                    defaultValue="UTC"
                    placeholder="UTC"
                  />
                </Stack>
              </Box>
              <HStack>
                <input
                  type="hidden"
                  name="groupNotifications"
                  value={groupNotifications ? "true" : "false"}
                />
                <Checkbox
                  id="release-group-notifications"
                  checked={groupNotifications}
                  onCheckedChange={handleGroupChange}
                />
                <Label htmlFor="release-group-notifications">
                  Group webhook notifications (send release.completed instead of
                  duplicate entry events)
                </Label>
              </HStack>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Create release
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function ReleaseCardActions({
  release,
  canPublish,
}: {
  release: Release
  canPublish: boolean
}) {
  const isPending = release.status === "pending"

  const canDelete =
    canPublish && (release.status === "pending" || release.status === "failed")

  const canRun = canPublish && isPending && release.readiness === "ready"

  const canRetrySkipped =
    canPublish &&
    (release.status === "partial" || release.status === "failed") &&
    release.skippedCount > 0

  return (
    <HStack>
      {isPending && canPublish && (
        <Form
          action={`/dashboard/releases/${release.id}/execute`}
          method="post"
        >
          {({ processing }) => (
            <Button type="submit" size="sm" disabled={processing || !canRun}>
              Run release
            </Button>
          )}
        </Form>
      )}
      {canRetrySkipped && (
        <Form
          action={`/dashboard/releases/${release.id}/retry-skipped`}
          method="post"
        >
          {({ processing }) => (
            <>
              <input type="hidden" name="refreshExpected" value="true" />
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Retry skipped
              </Button>
            </>
          )}
        </Form>
      )}
      {canDelete && (
        <Form action={`/dashboard/releases/${release.id}`} method="delete">
          {({ processing }) => (
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={processing}
            >
              Delete
            </Button>
          )}
        </Form>
      )}
    </HStack>
  )
}

export function ReleaseCard({
  release,
  canPublish,
}: {
  release: Release
  canPublish: boolean
}) {
  const isPending = release.status === "pending"

  const modeLabel =
    release.mode === "allow_partial" ? "Allow partial" : "All required"

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.headerRow)} />}>
          <Stack>
            <HStack>
              <Heading render={<h2>{release.name}</h2>} />
              <Badge variant={statusVariant(release.status)}>
                {release.status}
              </Badge>
              {isPending && (
                <Badge
                  variant={
                    release.readiness === "ready" ? "default" : "outline"
                  }
                >
                  {release.readiness}
                </Badge>
              )}
              <Badge variant="outline">{modeLabel}</Badge>
            </HStack>
            <Text size="small" tone="muted">
              {releaseSummaryLine(release)}
            </Text>
            {release.failureReason && (
              <Text size="small" tone="destructive">
                Failure reason: {release.failureReason}
              </Text>
            )}
          </Stack>
          <ReleaseCardActions canPublish={canPublish} release={release} />
        </Box>
        {release.items.length === 0 ? (
          <Text size="small" tone="muted">
            No entries added yet. Open an entry editor to add a pinned revision
            to this release.
          </Text>
        ) : (
          <Stack>
            {release.items.map((item) => (
              <ReleaseItemRow
                key={item.id}
                isPending={isPending}
                item={item}
                releaseId={release.id}
              />
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function ReleaseItemStatusBadge({
  item,
  isPending,
}: {
  item: ReleaseItem
  isPending: boolean
}) {
  if (isPending) {
    return (
      <Badge variant={item.ready ? "default" : "destructive"}>
        {item.ready ? "Ready" : (item.readinessReason ?? "Blocked")}
      </Badge>
    )
  }

  const succeeded =
    item.outcome === "published" || item.outcome === "unpublished"

  const detail = item.outcomeDetail ? ` (${item.outcomeDetail})` : ""

  return (
    <Badge variant={succeeded ? "default" : "outline"}>
      {item.outcome}
      {detail}
    </Badge>
  )
}

export function ReleaseItemActions({
  releaseId,
  item,
}: {
  releaseId: string
  item: ReleaseItem
}) {
  const nextAction = item.action === "publish" ? "unpublish" : "publish"

  return (
    <HStack>
      <Form
        action={`/dashboard/releases/${releaseId}/items/${item.id}`}
        method="patch"
      >
        {({ processing }) => (
          <>
            <input type="hidden" name="action" value={nextAction} />
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={processing}
            >
              Switch to {nextAction}
            </Button>
          </>
        )}
      </Form>
      <Form
        action={`/dashboard/releases/${releaseId}/items/${item.id}`}
        method="delete"
      >
        {({ processing }) => (
          <Button
            type="submit"
            size="sm"
            variant="outline"
            disabled={processing}
          >
            Remove
          </Button>
        )}
      </Form>
    </HStack>
  )
}

export function ReleaseItemRow({
  releaseId,
  item,
  isPending,
}: {
  releaseId: string
  item: ReleaseItem
  isPending: boolean
}) {
  const editHref = item.locale
    ? `/dashboard/content/${item.typeId}/${item.documentId}/edit?locale=${encodeURIComponent(item.locale)}`
    : `/dashboard/content/${item.typeId}/${item.documentId}/edit`

  const title = item.documentTitle ?? item.documentId

  return (
    <Box render={<div {...stylex.props(styles.row)} />}>
      <Stack>
        <HStack>
          <Link href={editHref}>
            <strong>{title}</strong>
          </Link>
          {item.typeLabel && <Badge variant="outline">{item.typeLabel}</Badge>}
          {item.locale && <Badge variant="secondary">{item.locale}</Badge>}
          <Badge variant="outline">{item.action}</Badge>
          <ReleaseItemStatusBadge isPending={isPending} item={item} />
        </HStack>
        <Text size="small" tone="muted">
          Draft: {item.expectedDraft || "none"} · Published:{" "}
          {item.expectedPublished || "none"}
        </Text>
      </Stack>
      {isPending && <ReleaseItemActions item={item} releaseId={releaseId} />}
    </Box>
  )
}

const styles = stylex.create({
  card: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 4)`,
    maxInlineSize: "64rem",
  },
  grid: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    gridTemplateColumns: "repeat(auto-fit, minmax(14rem, 1fr))",
  },
  headerRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 2.5)`,
    paddingInline: `calc(${tokens["--spacing"]} * 3)`,
  },
})

export { ReleasesIndex as default }
