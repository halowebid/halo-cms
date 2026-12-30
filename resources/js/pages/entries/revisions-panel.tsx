import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"
import { useState } from "react"

import type {
  Entry,
  EntryRevision,
  Field,
  FieldValue,
  PostType,
  RevisionDiff,
} from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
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
import { fetchRevisionDiff } from "@/lib/editorial-api"
import { isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

const originLabels = new Map<string, string>([
  ["create", "Created"],
  ["update", "Saved draft"],
  ["duplicate", "Duplicated"],
  ["restore_revision", "Restored"],
  ["autosave", "Autosaved"],
])

function summarizeRevisionValue(value: FieldValue | undefined): string {
  if (value === undefined || value === null) return "Empty"

  if (isString(value)) {
    if (value.length === 0) return "Empty"

    return value.length > 80 ? `${value.slice(0, 77)}...` : value
  }

  const encoded = JSON.stringify(value)

  return encoded.length > 80 ? `${encoded.slice(0, 77)}...` : encoded
}

export function RevisionsPanel({
  base,
  postType,
  entry,
  draftId,
  revisions,
  dirty,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
  revisions: EntryRevision[]
  dirty: boolean
}) {
  const currentRevision = revisions.find((rev) => rev.current)

  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h2>Revision history</h2>} />
        <Text size="small" tone="muted">
          Restoring an earlier version creates a new draft revision and leaves
          older snapshots intact.
        </Text>
        {revisions.length >= 2 && (
          <RevisionCompareBox
            base={base}
            entryId={entry.id}
            revisions={revisions}
          />
        )}
        <Box render={<ul {...stylex.props(styles.list)} />}>
          {revisions.map((revision) => (
            <RevisionItem
              key={revision.id}
              base={base}
              currentRevision={currentRevision}
              dirty={dirty}
              draftId={draftId}
              entry={entry}
              fields={postType.fields}
              postType={postType}
              revision={revision}
            />
          ))}
        </Box>
      </Stack>
    </Box>
  )
}

export function RevisionCompareBox({
  base,
  entryId,
  revisions,
}: {
  base: string
  entryId: string
  revisions: EntryRevision[]
}) {
  const [leftId, setLeftId] = useState(
    () => revisions[1]?.id ?? revisions[0]?.id ?? "",
  )

  const [rightId, setRightId] = useState(() => revisions[0]?.id ?? "")
  const [diff, setDiff] = useState<RevisionDiff | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")

  const handleLeft = useEventCallback((value: string | null) => {
    setLeftId(value ?? "")
  })

  const handleRight = useEventCallback((value: string | null) => {
    setRightId(value ?? "")
  })

  const compare = useEventCallback(async () => {
    if (!leftId || !rightId) return
    setLoading(true)
    setError("")

    const body = await fetchRevisionDiff(
      `${base}/${entryId}/revisions/compare?left=${encodeURIComponent(leftId)}&right=${encodeURIComponent(rightId)}`,
    )

    setLoading(false)

    if (!body) {
      setError("Could not compare the selected revisions.")

      return
    }

    setDiff(body)
  })

  const handleCompareClick = useEventCallback(() => {
    void compare()
  })

  const labelMap = new Map<string, string>()

  for (const rev of revisions) {
    const tag = rev.current
      ? "Current"
      : (originLabels.get(rev.origin) ?? rev.origin)

    labelMap.set(rev.id, `${tag} · ${rev.createdAt}`)
  }

  return (
    <Box render={<div {...stylex.props(styles.compareBox)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.row)} />}>
          <Stack>
            <Label htmlFor={`rev-left-${entryId}`}>Base revision</Label>
            <Select value={leftId} onValueChange={handleLeft}>
              <SelectTrigger id={`rev-left-${entryId}`}>
                <SelectValue>{labelMap.get(leftId) ?? leftId}</SelectValue>
              </SelectTrigger>
              <SelectPopup>
                {revisions.map((rev) => (
                  <SelectItem key={rev.id} value={rev.id}>
                    {labelMap.get(rev.id)}
                  </SelectItem>
                ))}
              </SelectPopup>
            </Select>
          </Stack>
          <Stack>
            <Label htmlFor={`rev-right-${entryId}`}>Target revision</Label>
            <Select value={rightId} onValueChange={handleRight}>
              <SelectTrigger id={`rev-right-${entryId}`}>
                <SelectValue>{labelMap.get(rightId) ?? rightId}</SelectValue>
              </SelectTrigger>
              <SelectPopup>
                {revisions.map((rev) => (
                  <SelectItem key={rev.id} value={rev.id}>
                    {labelMap.get(rev.id)}
                  </SelectItem>
                ))}
              </SelectPopup>
            </Select>
          </Stack>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={loading || !leftId || !rightId}
            onClick={handleCompareClick}
          >
            {loading ? "Comparing..." : "Compare revisions"}
          </Button>
        </Box>
        {error && (
          <Text size="small" tone="destructive" role="alert">
            {error}
          </Text>
        )}
        {diff && (
          <Stack>
            {diff.fields.map((field) => (
              <Box
                key={field.fieldId ?? field.fieldKey}
                render={<div {...stylex.props(styles.diffRow)} />}
              >
                <Box render={<div {...stylex.props(styles.row)} />}>
                  <strong>{field.label || field.fieldKey}</strong>
                  {field.renamed && (
                    <Badge variant="outline">
                      Renamed from {field.leftLabel ?? field.leftKey ?? ""}
                    </Badge>
                  )}
                  <Badge variant={field.changed ? "default" : "secondary"}>
                    {field.changed ? "Changed" : "Unchanged"}
                  </Badge>
                </Box>
                <Text size="small" tone="muted">
                  {field.leftValue || "(empty)"} {" -> "}{" "}
                  {field.rightValue || "(empty)"}
                </Text>
                {field.rows && field.rows.length > 0 && (
                  <Stack>
                    {field.rows.map((row) => (
                      <Text key={row.rowId} size="small" tone="muted">
                        Row {row.rowId}: {row.status}
                        {row.status === "moved"
                          ? ` (${row.leftIndex + 1} -> ${row.rightIndex + 1})`
                          : ""}
                      </Text>
                    ))}
                  </Stack>
                )}
              </Box>
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function RevisionItem({
  base,
  postType,
  entry,
  draftId,
  fields,
  revision,
  currentRevision,
  dirty,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
  fields: Field[]
  revision: EntryRevision
  currentRevision?: EntryRevision
  dirty: boolean
}) {
  const [operationId] = useState(() => nanoid())
  const label = originLabels.get(revision.origin) ?? revision.origin

  const changedFields =
    !revision.current && currentRevision
      ? fields.filter((field) => {
          const prev = summarizeRevisionValue(revision.values[field.id])
          const curr = summarizeRevisionValue(currentRevision.values[field.id])

          return prev !== curr
        })
      : []

  return (
    <Box render={<li {...stylex.props(styles.item)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.row)} />}>
          <Badge variant={revision.current ? "default" : "secondary"}>
            {revision.current ? "Current draft" : label}
          </Badge>
          <Text size="small" tone="muted">
            {revision.createdAt}
          </Text>
          <Text size="small" tone="muted">
            by {revision.actor}
          </Text>
          {changedFields.length > 0 && (
            <Badge variant="outline">
              {changedFields.length}{" "}
              {changedFields.length === 1 ? "field changed" : "fields changed"}
            </Badge>
          )}
        </Box>
        <Box render={<details {...stylex.props(styles.details)} />}>
          <Box render={<summary {...stylex.props(styles.summary)} />}>
            {revision.current
              ? "Inspect snapshot values"
              : "Compare snapshot with current draft"}
          </Box>
          <Stack>
            {fields.map((field) => {
              const prev = summarizeRevisionValue(revision.values[field.id])

              const curr = currentRevision
                ? summarizeRevisionValue(currentRevision.values[field.id])
                : prev

              const changed = !revision.current && prev !== curr

              return (
                <Text key={field.id} size="small" tone="muted">
                  {field.label}: {prev}
                  {changed ? ` -> ${curr}` : ""}
                </Text>
              )
            })}
          </Stack>
        </Box>
        {!revision.current && (
          <Form
            action={`${base}/${entry.id}/revisions/${revision.id}/restore`}
            method="post"
          >
            {({ processing }) => (
              <Box render={<div {...stylex.props(styles.row)} />}>
                <input
                  type="hidden"
                  name="schemaRevision"
                  value={postType.activeId}
                />
                <input type="hidden" name="expectedDraft" value={draftId} />
                <input type="hidden" name="operationId" value={operationId} />
                <input
                  type="hidden"
                  name="locale"
                  value={entry.locale ?? postType.defaultLocale ?? ""}
                />
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing || dirty || entry.status === "in_trash"}
                >
                  Restore into draft
                </Button>
              </Box>
            )}
          </Form>
        )}
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  row: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: "0.625rem",
  },
  panel: {
    borderColor: tokens["--border"],
    borderRadius: "calc(var(--radius) + 0.5rem)",
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1rem",
    minInlineSize: 0,
    overflowWrap: "anywhere",
  },
  compareBox: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
  diffRow: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 2)`,
  },
  list: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    listStyle: "none",
    margin: 0,
    padding: 0,
  },
  item: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
  details: {
    marginBlockStart: `calc(${tokens["--spacing"]} * 1)`,
  },
  summary: {
    cursor: "pointer",
    fontSize: "0.875rem",
    color: tokens["--muted-foreground"],
  },
})
