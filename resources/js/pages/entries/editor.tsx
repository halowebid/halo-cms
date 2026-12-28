import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"
import { useState } from "react"

import type { Entry, Field, FieldValue, PostType } from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { FieldControl } from "@/components/fields/field-control"
import { focusInvalidInstallationField } from "@/components/installation-layout"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { UnsavedChanges } from "@/components/unsaved-changes"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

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

  const isSingleton = postType.kind === "singleton"

  return (
    <UnsavedChanges dirty={dirty}>
      <Workspace
        title={entry ? `Edit ${postType.label}` : `New ${postType.label}`}
      >
        <Button
          render={
            <Link
              href={isSingleton ? "/dashboard/post-types" : base}
              {...stylex.props(styles.button)}
            />
          }
          variant="outline"
        >
          {isSingleton ? "Post types" : `Back to ${postType.plural}`}
        </Button>
        <Text tone="muted">
          Changes are private drafts. Saving does not publish content.
        </Text>
        <Form
          action={entry ? `${base}/${entry.id}` : base}
          method={entry ? "patch" : "post"}
          onError={focusInvalidInstallationField}
        >
          {({ errors, processing }) => (
            <Box render={<div {...stylex.props(styles.form)} />}>
              <FormErrors errors={errors} excludeFields={postType.fields} />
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
              {postType.fields.map((field) => {
                const sourceField =
                  field.kind === "slug" && field.constraints?.sourceKey
                    ? postType.fields.find(
                        (candidate) =>
                          candidate.key === field.constraints?.sourceKey,
                      )
                    : undefined

                const sourceRaw = sourceField
                  ? values[sourceField.id]
                  : undefined

                const sourceValue =
                  sourceRaw != null && !(sourceRaw instanceof Object)
                    ? `${sourceRaw}`
                    : undefined

                return (
                  <EntryField
                    key={field.id}
                    field={field}
                    value={values[field.id]}
                    error={errors[field.key]}
                    sourceValue={sourceValue}
                    onChange={changeValue}
                  />
                )
              })}
              <Button
                type="submit"
                render={<button {...stylex.props(styles.button)} />}
                disabled={processing || entry?.status === "in_trash"}
              >
                Save draft
              </Button>
            </Box>
          )}
        </Form>
        {entry && (
          <Box render={<div {...stylex.props(styles.actions)} />}>
            {!isSingleton && entry.status === "draft" && (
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
          </Box>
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
            render={<button {...stylex.props(styles.button)} />}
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
  error,
  sourceValue,
  onChange,
}: {
  field: Field
  value: FieldValue | undefined
  error?: string
  sourceValue?: string
  onChange: (id: string, value: FieldValue) => void
}) {
  const change = useEventCallback((value: FieldValue) => {
    onChange(field.id, value)
  })

  const clearField = useEventCallback(() => onChange(field.id, null))

  return (
    <Stack>
      <FieldControl
        field={field}
        value={value}
        error={error}
        sourceValue={sourceValue}
        onChange={change}
      />
      {!field.required && value != null && (
        <Button
          onClick={clearField}
          variant="outline"
          render={<button {...stylex.props(styles.button)} />}
        >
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
    if (
      !(field.id in values) ||
      JSON.stringify(values[field.id]) ===
        JSON.stringify(entry?.values[field.id])
    )
      continue

    if (values[field.id] === null) clear.push(field.id)
    else changes[field.id] = values[field.id]
  }

  return { changes, clear }
}

const styles = stylex.create({
  form: {
    display: "flex",
    flexDirection: "column",
    gap: `calc(${tokens["--spacing"]} * 4)`,
    maxInlineSize: "48rem",
    minInlineSize: 0,
  },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  button: {
    alignSelf: "flex-start",
    maxInlineSize: "100%",
    blockSize: "auto",
    minBlockSize: "2.5rem",
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    textAlign: "center",
  },
})
