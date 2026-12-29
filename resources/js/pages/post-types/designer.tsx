import type { ChangeEvent, ReactNode } from "react"

import { Form, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { PlusIcon, ArrowLeftIcon } from "lucide-react"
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
import { fieldKindLabel, fieldKinds } from "@/lib/field-kinds"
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
  initiallyOpen: boolean
  localId: string
  field: Field
}

export function useDesignerFields(
  initial: PostType | undefined,
  markDirty: () => void,
) {
  const [fields, setFields] = useState<DesignerField[]>(() =>
    (
      initial?.fields ?? [
        { id: "", key: "title", label: "Title", kind: "text", required: false },
      ]
    ).map((field, index) => ({
      initiallyOpen: index === 0 || !field.label,
      localId: field.id || `initial-${index}`,
      field,
    })),
  )

  const [announcement, setAnnouncement] = useState("")

  const addField = useEventCallback(() => {
    markDirty()
    const localId = nanoid()
    setFields([
      ...fields,
      {
        initiallyOpen: true,
        localId,
        field: { id: "", key: "", label: "", kind: "text", required: false },
      },
    ])
    requestAnimationFrame(() =>
      document.getElementById(`field-label-${localId}`)?.focus(),
    )
  })

  const updateField = useEventCallback((id: string, change: Partial<Field>) => {
    markDirty()
    setFields(
      fields.map((item) =>
        item.localId === id
          ? { ...item, field: { ...item.field, ...change } }
          : item,
      ),
    )
  })

  const removeField = useEventCallback((id: string) => {
    markDirty()
    const index = fields.findIndex((item) => item.localId === id)
    const remaining = fields.filter((item) => item.localId !== id)
    setFields(remaining)
    setAnnouncement(`${fields[index].field.label || "Field"} removed.`)
    const next = remaining[index] ?? remaining[index - 1]
    requestAnimationFrame(() =>
      document
        .getElementById(next ? `summary-${next.localId}` : "add-field")
        ?.focus(),
    )
  })

  const moveField = useEventCallback((id: string, direction: number) => {
    const next = [...fields]
    const index = next.findIndex((item) => item.localId === id)
    const target = index + direction

    if (index < 0 || target < 0 || target >= next.length) return
    const item = next[index]
    next.splice(index, 1)
    next.splice(target, 0, item)
    markDirty()
    setFields(next)
    setAnnouncement(
      `${item.field.label || "Field"} moved to position ${target + 1}.`,
    )
    requestAnimationFrame(() =>
      document.getElementById(`field-label-${id}`)?.focus(),
    )
  })

  return { fields, announcement, addField, updateField, removeField, moveField }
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

  const {
    fields,
    announcement,
    addField,
    updateField,
    removeField,
    moveField,
  } = useDesignerFields(initial, markDirty)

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

  return (
    <UnsavedChanges dirty={dirty}>
      <Workspace title={postType ? `Edit ${postType.label}` : "New post type"}>
        <Box>
          <Button render={<Link href={base} />} variant="ghost" size="sm">
            <ArrowLeftIcon size={16} aria-hidden />
            All post types
          </Button>
        </Box>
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
              <Box render={<div {...stylex.props(styles.workbench)} />}>
                <Stack>
                  <Box render={<div {...stylex.props(styles.bar)} />}>
                    <Heading render={<h2>Fields ({fields.length})</h2>} />
                    <Button id="add-field" variant="outline" onClick={addField}>
                      <PlusIcon size={16} aria-hidden />
                      Add field
                    </Button>
                  </Box>
                  <Box
                    aria-live="polite"
                    render={<div {...stylex.props(styles.status)} />}
                  >
                    {announcement}
                  </Box>
                  {fields.length === 0 && (
                    <Text tone="muted">
                      Add a field to start building your form.
                    </Text>
                  )}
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
                </Stack>
                <Box render={<div {...stylex.props(styles.preview)} />}>
                  <DesignerPreviewPanel
                    typeKey={key}
                    fields={fields}
                    roles={roles}
                  />
                </Box>
              </Box>
              <Box render={<div {...stylex.props(styles.bar)} />}>
                <Text tone="muted" size="small">
                  Save first, then activate for draft edits. Neither step
                  publishes content.
                </Text>
                <Button type="submit" disabled={processing}>
                  {processing ? "Saving…" : "Save definition"}
                </Button>
              </Box>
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
        <Heading render={<h2>Post type details</h2>} />
        <Box render={<div {...stylex.props(styles.inputs)} />}>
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
                <SelectValue>
                  {kind === "collection" ? "Collection" : "Singleton"}
                </SelectValue>
              </SelectTrigger>
              <SelectPopup>
                <SelectItem value="collection">Collection</SelectItem>
                <SelectItem value="singleton">Singleton</SelectItem>
              </SelectPopup>
            </Select>
          </Stack>
        </Box>
        <Text tone="muted" size="small">
          A collection holds many entries. A singleton holds one. Key and type
          lock after the first save.
        </Text>
        <details open={activeHasLocales || Boolean(isEditing && hasLocales)}>
          <summary {...stylex.props(styles.summary)}>
            Languages {hasLocales ? `(${localesInput})` : "(optional)"}
          </summary>
          <Box render={<div {...stylex.props(styles.inputs, styles.inset)} />}>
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
          </Box>
        </details>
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
        <Heading render={<h2>Live preview</h2>} />
        <Text tone="muted">
          Editors see these fields in this order. No entry data is shown.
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
              ? "Add a field to see a preview."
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
      <details open={item.initiallyOpen}>
        <summary id={`summary-${localId}`} {...stylex.props(styles.summary)}>
          <strong>{field.label || "Untitled field"}</strong> ·{" "}
          {fieldKindLabel(field.kind)}
          {field.required ? " · Required" : ""}
        </summary>
        <Box render={<div {...stylex.props(styles.inset)} />}>
          <Stack>
            <Box render={<div {...stylex.props(styles.inputs)} />}>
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
            </Box>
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
                  Translate per locale (unchecked shares one value across
                  locales)
                </Label>
              </HStack>
            )}
            <details>
              <summary {...stylex.props(styles.summary)}>
                Field settings and validation
              </summary>
              <Box render={<div {...stylex.props(styles.inset)} />}>
                <FieldConstraintSettings
                  localId={localId}
                  field={field}
                  allFields={allFields}
                  availableTypes={availableTypes}
                  activeField={activeField}
                  uniqueLocked={uniqueLocked}
                  onUpdate={patchField}
                />
              </Box>
            </details>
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
      </details>
    </Box>
  )
}

const styles = stylex.create({
  workbench: {
    display: "grid",
    alignItems: "start",
    gap: "1.5rem",
    gridTemplateColumns: {
      default: "minmax(0, 1fr)",
      "@media (min-width: 1152px)": "minmax(0, 1.65fr) minmax(0, 1fr)",
    },
  },
  preview: {
    position: { default: "static", "@media (min-width: 1152px)": "sticky" },
    top: "5rem",
    backgroundColor: tokens["--muted"],
    borderRadius: tokens["--radius"],
    overflowWrap: "anywhere",
  },
  bar: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: "0.75rem",
    flexWrap: "wrap",
  },
  status: {
    position: "absolute",
    clipPath: "inset(50%)",
    inlineSize: 1,
    blockSize: 1,
    overflow: "hidden",
  },
  inputs: {
    display: "grid",
    gap: "1rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 12rem), 1fr))",
  },
  summary: {
    cursor: "pointer",
    fontSize: "0.9375rem",
    lineHeight: "1.75rem",
    overflowWrap: "anywhere",
  },
  inset: { marginBlockStart: "1rem" },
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
