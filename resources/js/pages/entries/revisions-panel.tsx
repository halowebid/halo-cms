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
} from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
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
  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h2>Revision history</h2>} />
        <Text size="small" tone="muted">
          Restoring an earlier version creates a new draft revision and leaves
          older snapshots intact.
        </Text>
        <Box render={<ul {...stylex.props(styles.list)} />}>
          {revisions.map((revision) => (
            <RevisionItem
              key={revision.id}
              base={base}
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

export function RevisionItem({
  base,
  postType,
  entry,
  draftId,
  fields,
  revision,
  dirty,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
  fields: Field[]
  revision: EntryRevision
  dirty: boolean
}) {
  const [operationId] = useState(() => nanoid())
  const label = originLabels.get(revision.origin) ?? revision.origin

  return (
    <Box render={<li {...stylex.props(styles.item)} />}>
      <Stack>
        <HStack>
          <Badge variant={revision.current ? "default" : "secondary"}>
            {revision.current ? "Current draft" : label}
          </Badge>
          <Text size="small" tone="muted">
            {revision.createdAt}
          </Text>
          <Text size="small" tone="muted">
            by {revision.actor}
          </Text>
        </HStack>
        <Box render={<details {...stylex.props(styles.details)} />}>
          <Box render={<summary {...stylex.props(styles.summary)} />}>
            Inspect snapshot values
          </Box>
          <Stack>
            {fields.map((field) => {
              const raw = revision.values[field.id]

              return (
                <Text key={field.id} size="small" tone="muted">
                  {field.label}: {summarizeRevisionValue(raw)}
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
              <HStack>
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
              </HStack>
            )}
          </Form>
        )}
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  panel: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1rem",
    maxInlineSize: "48rem",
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
