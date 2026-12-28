import type { ChangeEvent } from "react"

import { Form, Link } from "@inertiajs/react"
import { nanoid } from "nanoid"
import { useState } from "react"

import type { Field, FieldKind, PostType } from "@/types/content"

import { ContentPage, FormErrors } from "@/components/content-page"
import { FieldControl } from "@/components/fields/field-control"
import { InstallationField } from "@/components/installation-layout"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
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
import { UnsavedChanges } from "@/components/unsaved-changes"
import { useEventCallback } from "@/hooks/use-event-callback"

const kinds: FieldKind[] = ["text", "textarea", "boolean", "integer"]

interface DesignerField {
  localId: string
  field: Field
}

export function PostTypeDesigner({ postType }: { postType?: PostType }) {
  const [fields, setFields] = useState<DesignerField[]>(() =>
    (postType?.fields ?? []).map((field) => ({ localId: field.id, field })),
  )

  const [kind, setKind] = useState<PostType["kind"]>(
    postType?.kind ?? "collection",
  )

  const [dirty, setDirty] = useState(false)
  const markDirty = useEventCallback(() => setDirty(true))
  const saved = useEventCallback(() => setDirty(false))
  const [announcement, setAnnouncement] = useState("")
  const base = "/dashboard/post-types"

  const changeKind = useEventCallback((value: PostType["kind"] | null) => {
    if (value !== null) {
      setKind(value)
      setDirty(true)
    }
  })

  const addField = useEventCallback(() => {
    setDirty(true)
    setFields([
      ...fields,
      {
        localId: nanoid(),
        field: { id: "", key: "", label: "", kind: "text", required: false },
      },
    ])
  })

  const updateField = useEventCallback((id: string, change: Partial<Field>) => {
    setDirty(true)
    setFields(
      fields.map((item) =>
        item.localId === id
          ? { ...item, field: { ...item.field, ...change } }
          : item,
      ),
    )
  })

  const removeField = useEventCallback((id: string) => {
    setDirty(true)
    setFields(fields.filter((item) => item.localId !== id))
  })

  const moveField = useEventCallback((id: string, direction: number) => {
    const next = [...fields]
    const index = next.findIndex((item) => item.localId === id)
    const target = index + direction

    if (index < 0 || target < 0 || target >= next.length) return
    const item = next[index]
    next.splice(index, 1)
    next.splice(target, 0, item)
    setDirty(true)
    setFields(next)
    setAnnouncement(
      `${item.field.label || "Field"} moved to position ${target + 1}.`,
    )
    requestAnimationFrame(() =>
      document.getElementById(`field-label-${id}`)?.focus(),
    )
  })

  return (
    <UnsavedChanges dirty={dirty}>
      <ContentPage
        title={postType ? `Edit ${postType.label}` : "New post type"}
      >
        <Button render={<Link href={base} />} variant="outline">
          All post types
        </Button>
        <Form
          onChange={markDirty}
          onSuccess={saved}
          action={postType ? `${base}/${postType.id}` : base}
          method={postType ? "patch" : "post"}
        >
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <InstallationField
                label="Label"
                name="label"
                defaultValue={postType?.label ?? ""}
                required
              />
              <InstallationField
                label="Plural label"
                name="plural"
                defaultValue={postType?.plural ?? ""}
                required
              />
              <InstallationField
                label="Key"
                name="key"
                defaultValue={postType?.key ?? ""}
                required
              />
              <Stack>
                <Label htmlFor="type-kind">Type</Label>
                <Select value={kind} onValueChange={changeKind}>
                  <SelectTrigger id="type-kind">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectPopup>
                    <SelectItem value="collection">Collection</SelectItem>
                    <SelectItem value="singleton">Singleton</SelectItem>
                  </SelectPopup>
                </Select>
              </Stack>
              <input type="hidden" name="kind" value={kind} />
              <input
                type="hidden"
                name="candidateId"
                value={postType?.candidateId ?? ""}
              />
              <input
                type="hidden"
                name="activeId"
                value={postType?.activeId ?? ""}
              />
              <input
                type="hidden"
                name="fieldsJson"
                value={JSON.stringify(fields.map((item) => item.field))}
              />
              <Text variant="label">Fields</Text>
              <Box aria-live="polite">{announcement}</Box>
              {fields.map((item, index) => (
                <DesignerFieldRow
                  key={item.localId}
                  item={item}
                  index={index}
                  count={fields.length}
                  onUpdate={updateField}
                  onMove={moveField}
                  onRemove={removeField}
                />
              ))}
              <Button variant="outline" onClick={addField}>
                Add field
              </Button>
              <Text variant="label">Preview</Text>
              {fields.map((item) => (
                <FieldControl
                  key={item.localId}
                  field={item.field}
                  controlId={`preview-${item.localId}`}
                  value={undefined}
                  preview
                />
              ))}
              <Button type="submit" disabled={processing}>
                Save definition
              </Button>
            </Stack>
          )}
        </Form>
        {postType?.candidateId && (
          <Form action={`${base}/${postType.id}/activations`} method="post">
            {({ errors, processing }) => (
              <Stack>
                <FormErrors errors={errors} />
                <input
                  type="hidden"
                  name="candidateId"
                  value={postType.candidateId}
                />
                <input
                  type="hidden"
                  name="activeId"
                  value={postType.activeId}
                />
                <Text>
                  Activation changes the form used for new draft edits. It does
                  not publish content.
                </Text>
                <Button
                  type="submit"
                  disabled={
                    processing ||
                    dirty ||
                    postType.candidateId === postType.activeId
                  }
                >
                  Activate definition
                </Button>
              </Stack>
            )}
          </Form>
        )}
        {postType?.activeId && (
          <Button
            render={<Link href={`/dashboard/content/${postType.id}`} />}
            variant="outline"
          >
            Open workspace
          </Button>
        )}
      </ContentPage>
    </UnsavedChanges>
  )
}

export function DesignerFieldRow({
  item,
  index,
  count,
  onUpdate,
  onMove,
  onRemove,
}: {
  item: DesignerField
  index: number
  count: number
  onUpdate: (id: string, change: Partial<Field>) => void
  onMove: (id: string, direction: number) => void
  onRemove: (id: string) => void
}) {
  const { field, localId } = item

  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onUpdate(localId, { label: event.target.value })
    },
  )

  const changeKey = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onUpdate(localId, { key: event.target.value })
  })

  const changeKind = useEventCallback((value: FieldKind | null) => {
    if (value !== null) onUpdate(localId, { kind: value })
  })

  const changeRequired = useEventCallback((required: boolean) => {
    onUpdate(localId, { required })
  })

  const moveUp = useEventCallback(() => {
    onMove(localId, -1)
  })

  const moveDown = useEventCallback(() => {
    onMove(localId, 1)
  })

  const remove = useEventCallback(() => {
    onRemove(localId)
  })

  return (
    <Stack>
      <Text>Field {index + 1}</Text>
      <Stack>
        <Label htmlFor={`field-label-${localId}`}>Field label</Label>
        <Input
          id={`field-label-${localId}`}
          value={field.label}
          onChange={changeLabel}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-key-${localId}`}>Field key</Label>
        <Input
          id={`field-key-${localId}`}
          value={field.key}
          onChange={changeKey}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-kind-${localId}`}>Field type</Label>
        <Select value={field.kind} onValueChange={changeKind}>
          <SelectTrigger id={`field-kind-${localId}`}>
            <SelectValue />
          </SelectTrigger>
          <SelectPopup>
            {kinds.map((kind) => (
              <SelectItem key={kind} value={kind}>
                {kind}
              </SelectItem>
            ))}
          </SelectPopup>
        </Select>
      </Stack>
      <HStack>
        <Checkbox
          id={`required-${localId}`}
          checked={field.required}
          onCheckedChange={changeRequired}
        />
        <Label htmlFor={`required-${localId}`}>Required</Label>
      </HStack>
      <HStack>
        <Button
          id={`move-${localId}--1`}
          disabled={index === 0}
          onClick={moveUp}
          variant="outline"
        >
          Move up
        </Button>
        <Button
          id={`move-${localId}-1`}
          disabled={index === count - 1}
          onClick={moveDown}
          variant="outline"
        >
          Move down
        </Button>
        <Button onClick={remove} variant="destructive-outline">
          Remove
        </Button>
      </HStack>
    </Stack>
  )
}
