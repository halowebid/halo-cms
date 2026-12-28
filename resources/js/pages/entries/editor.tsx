import { Form, Link } from "@inertiajs/react"
import { nanoid } from "nanoid"
import { useState } from "react"

import type { Entry, Field, FieldValue, PostType } from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { FieldControl } from "@/components/fields/field-control"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { UnsavedChanges } from "@/components/unsaved-changes"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"

export function EntryEditor({
  postType,
  entry,
}: {
  postType: PostType
  entry?: Entry
}) {
  const [values, setValues] = useState<Record<string, FieldValue>>(
    entry?.values ??
      Object.fromEntries(
        postType.fields
          .filter((field) => field.kind === "boolean")
          .map((field) => [field.id, false]),
      ),
  )

  const [operationId] = useState(() => nanoid())
  const base = `/dashboard/content/${postType.id}`
  const { changes, clear } = entryChanges(postType.fields, values, entry)

  const dirty = Object.keys(changes).length > 0 || clear.length > 0

  const changeValue = useEventCallback((id: string, value: FieldValue) => {
    setValues((current) => ({ ...current, [id]: value }))
  })

  return (
    <UnsavedChanges dirty={dirty}>
      <Workspace
        title={entry ? `Edit ${postType.label}` : `New ${postType.label}`}
      >
        <Button render={<Link href={base} />} variant="outline">
          Back to {postType.plural}
        </Button>
        <Text>
          Changes are private drafts. Saving does not publish content.
        </Text>
        <Form
          action={entry ? `${base}/${entry.id}` : base}
          method={entry ? "patch" : "post"}
        >
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <input
                type="hidden"
                name="schemaRevision"
                value={postType.activeId}
              />
              <input
                type="hidden"
                name="expectedDraft"
                value={entry?.draftId ?? ""}
              />
              <input type="hidden" name="operationId" value={operationId} />
              <input
                type="hidden"
                name="changesJson"
                value={JSON.stringify(changes)}
              />
              <input
                type="hidden"
                name="clearJson"
                value={JSON.stringify(clear)}
              />
              {postType.fields.map((field) => (
                <EntryField
                  key={field.id}
                  field={field}
                  value={values[field.id]}
                  onChange={changeValue}
                />
              ))}
              <Button
                type="submit"
                disabled={processing || entry?.status === "in_trash"}
              >
                Save draft
              </Button>
            </Stack>
          )}
        </Form>
        {entry && (
          <HStack>
            {entry.status === "draft" && (
              <EntryAction
                base={base}
                postType={postType}
                entry={entry}
                action="duplicates"
                label="Duplicate"
                disabled={dirty}
              />
            )}
            <EntryAction
              base={base}
              postType={postType}
              entry={entry}
              action={entry.status === "in_trash" ? "restore" : "trash"}
              label={entry.status === "in_trash" ? "Restore" : "Move to trash"}
              disabled={dirty}
            />
          </HStack>
        )}
      </Workspace>
    </UnsavedChanges>
  )
}

export function EntryAction({
  base,
  postType,
  entry,
  action,
  label,
  disabled,
}: {
  base: string
  postType: PostType
  entry: Entry
  action: string
  label: string
  disabled: boolean
}) {
  const [operationId] = useState(() => nanoid())

  return (
    <Form action={`${base}/${entry.id}/${action}`} method="post">
      {({ errors, processing }) => (
        <Stack>
          <FormErrors errors={errors} />
          <input type="hidden" name="expectedDraft" value={entry.draftId} />
          <input
            type="hidden"
            name="schemaRevision"
            value={postType.activeId}
          />
          <input type="hidden" name="operationId" value={operationId} />
          <Button
            type="submit"
            disabled={processing || disabled}
            variant="outline"
          >
            {label}
          </Button>
        </Stack>
      )}
    </Form>
  )
}

export function EntryField({
  field,
  value,
  onChange,
}: {
  field: Field
  value: FieldValue | undefined
  onChange: (id: string, value: FieldValue) => void
}) {
  const change = useEventCallback((value: FieldValue) => {
    onChange(field.id, value)
  })

  const clearField = useEventCallback(() => onChange(field.id, null))

  return (
    <Stack>
      <FieldControl field={field} value={value} onChange={change} />
      {!field.required && value != null && (
        <Button onClick={clearField} variant="outline">
          Clear {field.label}
        </Button>
      )}
    </Stack>
  )
}

function entryChanges(
  fields: Field[],
  values: Record<string, FieldValue>,
  entry?: Entry,
) {
  const changes: Record<string, FieldValue> = {}
  const clear: string[] = []

  for (const field of fields) {
    if (!(field.id in values) || values[field.id] === entry?.values[field.id])
      continue

    if (values[field.id] === null) clear.push(field.id)
    else changes[field.id] = values[field.id]
  }

  return { changes, clear }
}
