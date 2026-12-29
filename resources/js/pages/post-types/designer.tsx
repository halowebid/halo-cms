import type { ChangeEvent, ReactNode } from "react"

import { Form, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"
import { useRef, useState } from "react"

import type {
  Field,
  FieldKind,
  JsonValue,
  MigrationReport,
  PostType,
  RoleSummary,
  TypeOption,
} from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { FieldControl } from "@/components/fields/field-control"
import { InstallationField } from "@/components/installation-layout"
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
import { UnsavedChanges } from "@/components/unsaved-changes"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { fieldKinds } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import { FieldConstraintSettings } from "./field-constraints"
import { FieldKindSelect } from "./nested-constraints"

function suggestKey(label: string) {
  return label
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .replace(/^[^a-z]+/, "")
    .slice(0, 64)
}

function suggestPlural(label: string) {
  if (!label) return ""

  if (/[^aeiou]y$/i.test(label)) return `${label.slice(0, -1)}ies`

  if (/(s|x|z|ch|sh)$/i.test(label)) return `${label}es`

  return `${label}s`
}

interface DesignerField {
  localId: string
  field: Field
}

export function PostTypeDesigner({
  postType,
  activePostType,
  availableTypes,
  roles,
  migrationPreview,
  startingPoint,
  imported,
  chooser,
  onDirtyChange,
}: {
  postType?: PostType
  activePostType?: PostType
  availableTypes?: TypeOption[]
  roles?: RoleSummary[]
  migrationPreview?: MigrationReport
  startingPoint?: PostType
  imported?: boolean
  chooser?: ReactNode
  onDirtyChange?: (dirty: boolean) => void
}) {
  const initial = postType ?? startingPoint

  const activeFields = new Map(
    (activePostType?.fields ?? []).map((field) => [field.id, field]),
  )

  const hasActiveType = Boolean(activePostType)

  const [fields, setFields] = useState<DesignerField[]>(() =>
    (
      initial?.fields ?? [
        { id: "", key: "title", label: "Title", kind: "text", required: false },
      ]
    ).map((field, index) => ({
      localId: field.id || `initial-${index}`,
      field,
    })),
  )

  const [label, setLabel] = useState(initial?.label ?? "")
  const [plural, setPlural] = useState(initial?.plural ?? "")
  const [key, setKey] = useState(initial?.key ?? "")
  const pluralEdited = useRef(Boolean(initial))
  const keyEdited = useRef(Boolean(initial))

  const [kind, setKind] = useState<PostType["kind"]>(
    initial?.kind ?? "collection",
  )

  const [localesInput, setLocalesInput] = useState(
    () => initial?.locales?.join(", ") ?? "",
  )

  const [defaultLocale, setDefaultLocale] = useState(
    initial?.defaultLocale ?? "",
  )

  const parsedLocales = localesInput
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean)

  const hasLocales = parsedLocales.length > 0

  const effectiveDefaultLocale =
    defaultLocale.trim() || (parsedLocales[0] ?? "")

  const [dirty, setDirtyState] = useState(false)

  const setDirty = useEventCallback((value: boolean) => {
    setDirtyState(value)
    onDirtyChange?.(value)
  })

  const markDirty = useEventCallback(() => setDirty(true))
  const saved = useEventCallback(() => setDirty(false))
  const [announcement, setAnnouncement] = useState("")
  const base = "/dashboard/post-types"

  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const value = event.target.value
      setLabel(value)

      if (!pluralEdited.current) setPlural(suggestPlural(value))

      if (!keyEdited.current) setKey(suggestKey(value))
    },
  )

  const changePlural = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      pluralEdited.current = true
      setPlural(event.target.value)
    },
  )

  const changeKey = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    keyEdited.current = true
    setKey(event.target.value)
  })

  const changeKind = useEventCallback((value: PostType["kind"] | null) => {
    if (value !== null) {
      setKind(value)
      setDirty(true)
    }
  })

  const changeLocales = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setLocalesInput(event.target.value)
      setDirty(true)
    },
  )

  const changeDefaultLocale = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setDefaultLocale(event.target.value)
      setDirty(true)
    },
  )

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
      <Workspace title={postType ? `Edit ${postType.label}` : "New post type"}>
        <Button render={<Link href={base} />} variant="outline">
          All post types
        </Button>
        {chooser}
        <Form
          onChange={markDirty}
          onSuccess={saved}
          action={postType ? `${base}/${postType.id}` : base}
          method={postType ? "patch" : "post"}
        >
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <DesignerIdentityPanel
                label={label}
                plural={plural}
                typeKey={key}
                kind={kind}
                localesInput={localesInput}
                defaultLocale={defaultLocale}
                hasLocales={hasLocales}
                firstLocale={parsedLocales[0] ?? "en"}
                isEditing={Boolean(postType)}
                hasActiveType={hasActiveType}
                activeHasLocales={Boolean(activePostType?.locales?.length)}
                onChangeLabel={changeLabel}
                onChangePlural={changePlural}
                onChangeKey={changeKey}
                onChangeKind={changeKind}
                onChangeLocales={changeLocales}
                onChangeDefaultLocale={changeDefaultLocale}
              />
              {postType && <input type="hidden" name="key" value={key} />}
              <DesignerImportInputs
                fields={fields}
                groupKey={
                  !postType && imported ? startingPoint?.acfGroupKey : undefined
                }
                preserveFieldKeys={Boolean(postType ?? imported)}
              />
              <input type="hidden" name="kind" value={kind} />
              <input
                type="hidden"
                name="localesJson"
                value={hasLocales ? JSON.stringify(parsedLocales) : ""}
              />
              <input
                type="hidden"
                name="defaultLocale"
                value={hasLocales ? effectiveDefaultLocale : ""}
              />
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
              <Box render={<section {...stylex.props(styles.panel)} />}>
                <Stack>
                  <Heading render={<h2>2. Build your entry form</h2>} />
                  <Text tone="muted">
                    Add fields in the order editors should see them. Edit a
                    field key to stop automatic suggestions.
                  </Text>
                  <Box aria-live="polite">{announcement}</Box>
                  {fields.map((item, index) => (
                    <DesignerFieldRow
                      key={item.localId}
                      item={item}
                      index={index}
                      count={fields.length}
                      allFields={fields}
                      availableTypes={availableTypes}
                      activeField={activeFields.get(item.field.id)}
                      hasActiveType={hasActiveType}
                      hasLocales={hasLocales}
                      onUpdate={updateField}
                      onMove={moveField}
                      onRemove={removeField}
                    />
                  ))}
                  <Button variant="outline" onClick={addField}>
                    Add field
                  </Button>
                </Stack>
              </Box>
              <DesignerPreviewPanel
                typeKey={key}
                fields={fields}
                roles={roles}
              />
              <Text tone="muted">
                Saving stores a definition. Activate the saved definition
                separately to use it for draft edits. Neither step publishes
                content.
              </Text>
              <Button type="submit" disabled={processing}>
                Save definition
              </Button>
            </Stack>
          )}
        </Form>
        {postType?.candidateId && (
          <ActivationForm
            postType={postType}
            migrationPreview={migrationPreview}
            dirty={dirty}
          />
        )}
        {postType?.activeId && (
          <Button
            render={<Link href={`/dashboard/content/${postType.id}`} />}
            variant="outline"
          >
            Open workspace
          </Button>
        )}
      </Workspace>
    </UnsavedChanges>
  )
}

export function DesignerImportInputs({
  fields,
  groupKey,
  preserveFieldKeys,
}: {
  fields: DesignerField[]
  groupKey?: string
  preserveFieldKeys: boolean
}) {
  return (
    <>
      {groupKey && <input type="hidden" name="acfGroupKey" value={groupKey} />}
      <input
        type="hidden"
        name="fieldsJson"
        value={JSON.stringify(
          fields.map((item) => item.field),
          (property, value: JsonValue) =>
            !preserveFieldKeys && property === "acfFieldKey"
              ? undefined
              : value,
        )}
      />
    </>
  )
}

export function DesignerIdentityPanel({
  label,
  plural,
  typeKey,
  kind,
  localesInput,
  defaultLocale,
  hasLocales,
  firstLocale,
  isEditing,
  hasActiveType,
  activeHasLocales,
  onChangeLabel,
  onChangePlural,
  onChangeKey,
  onChangeKind,
  onChangeLocales,
  onChangeDefaultLocale,
}: {
  label: string
  plural: string
  typeKey: string
  kind: PostType["kind"]
  localesInput: string
  defaultLocale: string
  hasLocales: boolean
  firstLocale: string
  isEditing: boolean
  hasActiveType: boolean
  activeHasLocales: boolean
  onChangeLabel: (event: ChangeEvent<HTMLInputElement>) => void
  onChangePlural: (event: ChangeEvent<HTMLInputElement>) => void
  onChangeKey: (event: ChangeEvent<HTMLInputElement>) => void
  onChangeKind: (value: PostType["kind"] | null) => void
  onChangeLocales: (event: ChangeEvent<HTMLInputElement>) => void
  onChangeDefaultLocale: (event: ChangeEvent<HTMLInputElement>) => void
}) {
  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h2>1. Name your post type</h2>} />
        <Text tone="muted">
          For example, use “Article” for a collection of articles. The key is
          used to identify this type.
        </Text>
        <InstallationField
          label="Singular name"
          name="label"
          value={label}
          onChange={onChangeLabel}
          required
        />
        <InstallationField
          label="Plural label"
          name="plural"
          value={plural}
          onChange={onChangePlural}
          required
        />
        <InstallationField
          label="Key"
          name="key"
          value={typeKey}
          onChange={onChangeKey}
          disabled={isEditing}
          required
        />
        <Stack>
          <Label htmlFor="type-kind">Type</Label>
          <Select
            value={kind}
            onValueChange={onChangeKind}
            disabled={isEditing}
          >
            <SelectTrigger id="type-kind">
              <SelectValue />
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="collection">Collection</SelectItem>
              <SelectItem value="singleton">Singleton</SelectItem>
            </SelectPopup>
          </Select>
        </Stack>
        <Text tone="muted">
          Collection: many entries. Singleton: one entry. The key and type
          cannot change after the first save.
        </Text>
        <Stack>
          <Label htmlFor="type-locales">Enabled locales (optional)</Label>
          <Input
            id="type-locales"
            value={localesInput}
            placeholder="en, fr (leave blank for single-language)"
            disabled={hasActiveType && !activeHasLocales}
            onChange={onChangeLocales}
          />
        </Stack>
        {hasLocales && (
          <Stack>
            <Label htmlFor="type-default-locale">Default locale</Label>
            <Input
              id="type-default-locale"
              value={defaultLocale}
              placeholder={firstLocale}
              disabled={hasActiveType}
              onChange={onChangeDefaultLocale}
            />
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function DesignerPreviewPanel({
  typeKey,
  fields,
  roles,
}: {
  typeKey: string
  fields: DesignerField[]
  roles?: RoleSummary[]
}) {
  const [roleId, setRoleId] = useState("admin")
  const selectedRole = roles?.find((role) => role.id === roleId)

  const changeRole = useEventCallback((next: string | null) => {
    if (next !== null) setRoleId(next)
  })

  const roleCanAccessType =
    !selectedRole ||
    (selectedRole.manageContent &&
      (selectedRole.allowedTypes.length === 0 ||
        selectedRole.allowedTypes.includes(typeKey)))

  const deniedSet = new Set(selectedRole?.deniedFields ?? [])

  const visibleFields = roleCanAccessType
    ? fields.filter((item) => !deniedSet.has(`${typeKey}.${item.field.key}`))
    : []

  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h2>3. Preview the form</h2>} />
        <Text tone="muted">
          This is how your fields will appear to editors. Preview uses synthetic
          fields only and never exposes private entries.
        </Text>
        {roles && roles.length > 0 && (
          <Stack>
            <Label htmlFor="preview-role-select">Preview as role</Label>
            <Select value={roleId} onValueChange={changeRole}>
              <SelectTrigger id="preview-role-select">
                <SelectValue>
                  {selectedRole?.name ?? "Full administrator"}
                </SelectValue>
              </SelectTrigger>
              <SelectPopup>
                <SelectItem value="admin">Full administrator</SelectItem>
                {roles.map((role) => (
                  <SelectItem key={role.id} value={role.id}>
                    {role.name}
                  </SelectItem>
                ))}
              </SelectPopup>
            </Select>
          </Stack>
        )}
        {!roleCanAccessType && selectedRole && (
          <Text tone="muted">
            Role “{selectedRole.name}” does not have content access to this post
            type.
          </Text>
        )}
        {roleCanAccessType && visibleFields.length === 0 && (
          <Text tone="muted">
            {fields.length === 0
              ? "Add a field above to see a preview."
              : "All fields are hidden for this role."}
          </Text>
        )}
        {visibleFields.map((item) => (
          <FieldControl
            key={item.localId}
            field={item.field}
            controlId={`preview-${item.localId}`}
            value={undefined}
            preview
          />
        ))}
      </Stack>
    </Box>
  )
}

export function ActivationForm({
  postType,
  migrationPreview,
  dirty,
}: {
  postType: PostType
  migrationPreview?: MigrationReport
  dirty: boolean
}) {
  const {
    props: { menuActivateTypes, menuManageCMS },
  } = usePage<{ menuActivateTypes?: boolean; menuManageCMS: boolean }>()

  const canActivate = menuActivateTypes ?? menuManageCMS

  return (
    <Form
      action={`/dashboard/post-types/${postType.id}/activations`}
      method="post"
    >
      {({ errors, processing }) => (
        <Stack>
          <FormErrors errors={errors} />
          <input
            type="hidden"
            name="candidateId"
            value={postType.candidateId}
          />
          <input type="hidden" name="activeId" value={postType.activeId} />
          <Heading render={<h2>Activate saved definition</h2>} />
          <Text>
            {canActivate
              ? "Activation changes the form used for draft edits. It does not publish content. Save your changes before activating."
              : "Your role can draft schema changes, but activation requires separate permission."}
          </Text>
          {migrationPreview?.hasPendingChanges && (
            <Box render={<section {...stylex.props(styles.panel)} />}>
              <Stack>
                <Heading render={<h3>Migration preview</h3>} />
                <Text tone="muted" size="small">
                  Affected entries: {migrationPreview.affectedEntries} ·{" "}
                  {migrationPreview.compatible
                    ? "Compatible with existing entries"
                    : "Incompatible change requires review"}
                </Text>
                {migrationPreview.changes.length > 0 && (
                  <Box render={<ul />}>
                    {migrationPreview.changes.map((item) => (
                      <Box
                        key={`${item.fieldKey}-${item.change}-${item.detail}`}
                        render={<li />}
                      >
                        <Text size="small">{item.detail}</Text>
                      </Box>
                    ))}
                  </Box>
                )}
              </Stack>
            </Box>
          )}
          <Button
            type="submit"
            disabled={
              !canActivate ||
              processing ||
              dirty ||
              postType.candidateId === postType.activeId ||
              migrationPreview?.compatible === false
            }
          >
            Activate definition
          </Button>
        </Stack>
      )}
    </Form>
  )
}

export function DesignerFieldRow({
  item,
  index,
  count,
  allFields,
  availableTypes,
  activeField,
  hasActiveType,
  hasLocales,
  onUpdate,
  onMove,
  onRemove,
}: {
  item: DesignerField
  index: number
  count: number
  allFields: DesignerField[]
  availableTypes?: TypeOption[]
  activeField?: Field
  hasActiveType: boolean
  hasLocales: boolean
  onUpdate: (id: string, change: Partial<Field>) => void
  onMove: (id: string, direction: number) => void
  onRemove: (id: string) => void
}) {
  const { field, localId } = item
  const [keyEdited, setKeyEdited] = useState(Boolean(field.id))
  const locked = Boolean(activeField)

  const requiredLocked = locked
    ? !activeField?.required
    : hasActiveType && !field.required

  const uniqueLocked = locked && !activeField?.unique && field.kind !== "slug"

  const patchField = useEventCallback((change: Partial<Field>) => {
    onUpdate(localId, change)
  })

  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onUpdate(localId, {
        label: event.target.value,
        ...(!keyEdited && { key: suggestKey(event.target.value) }),
      })
    },
  )

  const changeKey = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    setKeyEdited(true)
    onUpdate(localId, { key: event.target.value })
  })

  const changeKind = useEventCallback((value: FieldKind | null) => {
    if (value !== null)
      onUpdate(localId, {
        kind: value,
        constraints: undefined,
        unique: undefined,
      })
  })

  const changeRequired = useEventCallback((required: boolean) => {
    onUpdate(localId, { required })
  })

  const changeLocalized = useEventCallback((localized: boolean) => {
    onUpdate(localId, { localized: localized || undefined })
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
    <Box
      render={
        <section
          {...stylex.props(styles.field)}
          aria-label={`Field ${index + 1}: ${field.label || "Untitled"}`}
        />
      }
    >
      <Stack>
        <Heading
          render={
            <h3>
              {index + 1}. {field.label || "Untitled field"}
            </h3>
          }
        />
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
            disabled={locked}
            onChange={changeKey}
          />
        </Stack>
        <FieldKindSelect
          id={`field-kind-${localId}`}
          label="Field type"
          value={field.kind}
          options={fieldKinds}
          disabled={locked}
          onChange={changeKind}
        />
        <HStack>
          <Checkbox
            id={`required-${localId}`}
            checked={field.required}
            disabled={requiredLocked}
            onCheckedChange={changeRequired}
          />
          <Label htmlFor={`required-${localId}`}>Required</Label>
        </HStack>
        {hasLocales && (
          <HStack>
            <Checkbox
              id={`localized-${localId}`}
              checked={Boolean(field.localized)}
              disabled={locked}
              onCheckedChange={changeLocalized}
            />
            <Label htmlFor={`localized-${localId}`}>
              Translate per locale (unchecked shares one value across locales)
            </Label>
          </HStack>
        )}
        <FieldConstraintSettings
          localId={localId}
          field={field}
          allFields={allFields}
          availableTypes={availableTypes}
          activeField={activeField}
          uniqueLocked={uniqueLocked}
          onUpdate={patchField}
        />
        {locked && (
          <Text tone="muted" size="small">
            Active field. Key and type cannot change after activation.
          </Text>
        )}
        {!locked && hasActiveType && (
          <Text tone="muted" size="small">
            New fields on an active post type start optional.
          </Text>
        )}
        <Box render={<div {...stylex.props(styles.fieldActions)} />}>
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
          <Button
            disabled={locked}
            onClick={remove}
            variant="destructive-outline"
          >
            Remove
          </Button>
        </Box>
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  panel: {
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    padding: { default: "0.75rem", "@media (min-width: 640px)": "1.5rem" },
    minInlineSize: 0,
  },
  fieldActions: {
    display: "flex",
    gap: "1rem",
    flexWrap: "wrap",
  },
  field: {
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    padding: { default: "0.75rem", "@media (min-width: 640px)": "1rem" },
    minInlineSize: 0,
  },
})
