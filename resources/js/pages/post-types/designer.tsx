import type { ChangeEvent, MouseEvent, ReactNode } from "react"

import { Form, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import {
  PlusIcon,
  ArrowLeftIcon,
  ArrowUpIcon,
  ArrowDownIcon,
  Link2Icon,
  TypeIcon,
  HashIcon,
  ListChecksIcon,
  LayersIcon,
  ImageIcon,
  Trash2Icon,
  EyeIcon,
} from "lucide-react"
import { nanoid } from "nanoid"
import { useRef, useState } from "react"

import type {
  CustomFieldRegistration,
  Field,
  FieldKind,
  FieldConstraints,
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
import {
  Dialog,
  DialogPopup,
  DialogPanel,
  DialogTitle,
  DialogFooter,
  DialogClose,
} from "@/components/ui/dialog"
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
import { fieldKindLabel, fieldKinds, isChoiceKind } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import { CustomFieldSelect } from "./custom-field-select"
import { FieldConstraintSettings } from "./field-constraints"
import { FieldIcon, IconLabel } from "./field-icon"
import { FieldKindSelect } from "./nested-constraints"
import { RelationConstraints, relationPatterns } from "./structured-constraints"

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

export function useDesignerFields(
  initial: PostType | undefined,
  markDirty: () => void,
  companions?: TypeOption[],
) {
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

  const [announcement, setAnnouncement] = useState("")

  const [editing, setEditing] = useState<
    DesignerField | "new" | "relation" | null
  >(null)

  const addField = useEventCallback(() => setEditing("new"))
  const addRelation = useEventCallback(() => setEditing("relation"))
  const closeEditor = useEventCallback(() => setEditing(null))

  const finish = useEventCallback((item: DesignerField) => {
    markDirty()

    if (editing === "new" || editing === "relation") {
      setFields([...fields, item])
      setAnnouncement(`${item.field.label} added.`)
    } else {
      setFields(
        fields.map((current) =>
          current.localId === item.localId ? item : current,
        ),
      )
      setAnnouncement(`${item.field.label} updated.`)
    }

    closeEditor()
  })

  const renameTarget = useEventCallback((previous: string, next: string) => {
    setFields((current) =>
      current.map((item) => {
        const { field } = item

        const settings = field.constraints

        if (field.kind !== "relation" || !settings) return item

        if (settings.targetTypeKey === previous) {
          return {
            ...item,
            field: {
              ...field,
              constraints: { ...settings, targetTypeKey: next },
            },
          }
        }

        if (
          settings.inverseKey === previous &&
          companions?.some((type) => type.key === settings.targetTypeKey)
        ) {
          return {
            ...item,
            field: { ...field, constraints: { ...settings, inverseKey: next } },
          }
        }

        return item
      }),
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
      document.getElementById(`summary-${id}`)?.focus(),
    )
  })

  return {
    fields,
    announcement,
    editing,
    setEditing,
    finish,
    closeEditor,
    addField,
    addRelation,
    removeField,
    renameTarget,
    moveField,
  }
}

export function useDesignerLocales(
  initial: PostType | undefined,
  markDirty: () => void,
) {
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

  const changeLocales = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setLocalesInput(event.target.value)
      markDirty()
    },
  )

  const changeDefaultLocale = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setDefaultLocale(event.target.value)
      markDirty()
    },
  )

  return {
    localesInput,
    defaultLocale,
    parsedLocales,
    hasLocales,
    effectiveDefaultLocale,
    changeLocales,
    changeDefaultLocale,
  }
}

export function useRelationPicker(addRelation: () => void) {
  const [relationPattern, setRelationPattern] = useState<
    (typeof relationPatterns)[number] | null
  >(null)

  const openRelation = useEventCallback(() => {
    setRelationPattern(null)
    addRelation()
  })

  const openRelationPattern = useEventCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      const pattern = relationPatterns.find(
        (item) => item.label === event.currentTarget.value,
      )

      if (!pattern) return

      setRelationPattern(pattern)
      addRelation()
    },
  )

  return { relationPattern, openRelation, openRelationPattern }
}

export function RelationShortcuts({
  openRelationPattern,
}: {
  openRelationPattern: (event: MouseEvent<HTMLButtonElement>) => void
}) {
  return (
    <>
      {" "}
      <Text size="small" tone="muted">
        Link entries such as posts and authors. Choose Add relation for
        guidance, or start with a pattern:
      </Text>
      <Box render={<div {...stylex.props(styles.tools)} />}>
        {relationPatterns.map((pattern) => (
          <Button
            key={pattern.label}
            variant="ghost"
            size="sm"
            value={pattern.label}
            onClick={openRelationPattern}
            aria-haspopup="dialog"
          >
            <FieldIcon kind="relation" constraints={pattern} />
            {pattern.label}
          </Button>
        ))}
      </Box>
    </>
  )
}

export function PostTypeDesigner({
  postType,
  activePostType,
  availableTypes,
  roles,
  customFields,
  migrationPreview,
  startingPoint,
  starter,
  imported,
  chooser,
  onDirtyChange,
}: {
  postType?: PostType
  activePostType?: PostType
  availableTypes?: TypeOption[]
  roles?: RoleSummary[]
  customFields?: CustomFieldRegistration[]
  migrationPreview?: MigrationReport
  startingPoint?: PostType
  starter?: { key: string; companions: TypeOption[] }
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

  const [dirty, setDirtyState] = useState(false)

  const setDirty = useEventCallback((value: boolean) => {
    setDirtyState(value)
    onDirtyChange?.(value)
  })

  const markDirty = useEventCallback(() => setDirty(true))
  const [saving, setSaving] = useState(false)
  const startSaving = useEventCallback(() => setSaving(true))
  const finishSaving = useEventCallback(() => setSaving(false))
  const saved = useEventCallback(() => setDirty(false))

  const {
    fields,
    announcement,
    addField,
    addRelation,
    editing,
    setEditing,
    finish,
    closeEditor,
    removeField,
    renameTarget,
    moveField,
  } = useDesignerFields(initial, markDirty, starter?.companions)

  const { relationPattern, openRelation, openRelationPattern } =
    useRelationPicker(addRelation)

  const base = "/dashboard/post-types"

  const rename = useEventCallback((next: string) => {
    renameTarget(key, next)
    setKey(next)
  })

  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const value = event.target.value
      setLabel(value)

      if (!pluralEdited.current) setPlural(suggestPlural(value))

      if (!keyEdited.current) rename(suggestKey(value))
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
    rename(event.target.value)
  })

  const changeKind = useEventCallback((value: PostType["kind"] | null) => {
    if (value !== null) {
      setKind(value)
      setDirty(true)
    }
  })

  const {
    localesInput,
    defaultLocale,
    parsedLocales,
    hasLocales,
    effectiveDefaultLocale,
    changeLocales,
    changeDefaultLocale,
  } = useDesignerLocales(initial, markDirty)

  return (
    <UnsavedChanges dirty={dirty}>
      <Workspace title={postType ? `Edit ${postType.label}` : "New post type"}>
        <Box render={<div {...stylex.props(styles.bar)} />}>
          <Button render={<Link href={base} />} variant="ghost" size="sm">
            <ArrowLeftIcon size={16} aria-hidden />
            All post types
          </Button>
          {postType?.activeId && (
            <Button
              render={<Link href={`/dashboard/content/${postType.id}`} />}
              variant="outline"
            >
              Open workspace
            </Button>
          )}
        </Box>
        {chooser}
        <Form
          id="save-definition"
          onStart={startSaving}
          onFinish={finishSaving}
          onChange={markDirty}
          onSuccess={saved}
          action={postType ? `${base}/${postType.id}` : base}
          method={postType ? "patch" : "post"}
        >
          {({ errors }) => (
            <Stack>
              <FormErrors errors={errors} />
              {starter && <StarterLinks starter={starter} fields={fields} />}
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
                    <Heading
                      render={
                        <h2
                          id="designer-fields"
                          tabIndex={-1}
                          {...stylex.props(styles.target)}
                        >
                          Fields ({fields.length})
                        </h2>
                      }
                    />
                  </Box>
                  <Box render={<div {...stylex.props(styles.tools)} />}>
                    <Button
                      id="add-field"
                      variant="outline"
                      onClick={addField}
                      aria-haspopup="dialog"
                    >
                      <PlusIcon size={16} aria-hidden />
                      Add field ({fieldKinds.length} types)
                    </Button>
                    <Button
                      variant="outline"
                      onClick={openRelation}
                      aria-haspopup="dialog"
                    >
                      <Link2Icon size={16} aria-hidden />
                      Add relation
                    </Button>
                  </Box>
                  <RelationShortcuts
                    openRelationPattern={openRelationPattern}
                  />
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
                      locked={activeFields.has(item.field.id)}
                      onEdit={setEditing}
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
            </Stack>
          )}
        </Form>
        {editing && (
          <FieldEditor
            editing={editing}
            allFields={fields}
            companions={starter?.companions}
            availableTypes={availableTypes}
            sourceKey={key}
            sourceLabel={label}
            sourcePlural={plural}
            relationPattern={relationPattern}
            activeFields={activeFields}
            customFields={customFields}
            hasActiveType={hasActiveType}
            hasLocales={hasLocales}
            onFinish={finish}
            onClose={closeEditor}
          />
        )}
        <DefinitionFooter
          postType={postType}
          migrationPreview={migrationPreview}
          availableTypes={availableTypes}
          saving={saving}
          dirty={dirty}
        />
      </Workspace>
    </UnsavedChanges>
  )
}

export function DefinitionFooter({
  postType,
  migrationPreview,
  availableTypes,
  saving,
  dirty,
}: {
  postType?: PostType
  migrationPreview?: MigrationReport
  availableTypes?: TypeOption[]
  saving: boolean
  dirty: boolean
}) {
  return (
    <>
      {" "}
      {migrationPreview?.hasPendingChanges && (
        <Box render={<section {...stylex.props(styles.panel)} />}>
          <Stack>
            <Heading render={<h2>Migration preview</h2>} />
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
      <Box render={<div {...stylex.props(styles.stickyActions)} />}>
        {postType?.candidateId ? (
          <ActivationForm
            postType={postType}
            migrationPreview={migrationPreview}
            availableTypes={availableTypes}
            saving={saving}
            dirty={dirty}
          />
        ) : (
          <DefinitionActions dirty={dirty} saving={saving} />
        )}
      </Box>
    </>
  )
}

export function StarterLinks({
  starter,
  fields,
}: {
  starter: { key: string; companions: TypeOption[] }
  fields: DesignerField[]
}) {
  const links = starter.companions.filter((item) =>
    fields.some(({ field }) => field.constraints?.targetTypeKey === item.key),
  )

  if (!links.length) return null

  return (
    <Box>
      <input type="hidden" name="starterKey" value={starter.key} />
      <Text variant="label">
        Linked post types: {links.map((item) => item.plural).join(", ")}
      </Text>
      <Text size="small" tone="muted">
        Save to create missing drafts. You can activate them together.
      </Text>
    </Box>
  )
}

export function DefinitionActions({
  dirty,
  saving,
  activating = false,
  notice,
  children,
}: {
  dirty: boolean
  saving: boolean
  activating?: boolean
  notice?: string
  children?: ReactNode
}) {
  return (
    <Box render={<div {...stylex.props(styles.bar, styles.saveBar)} />}>
      <Box render={<div {...stylex.props(styles.mobile)} />}>
        <Button variant="outline" size="sm" onClick={showPreview}>
          <EyeIcon size={16} aria-hidden />
          Preview
        </Button>
      </Box>
      <Box render={<div {...stylex.props(!notice && styles.desktop)} />}>
        <Text variant="label">
          {dirty ? "Unsaved changes" : "Post type definition"}
        </Text>
        <Text tone="muted" size="small">
          {notice ?? "Save first, then activate. Entries stay unpublished."}
        </Text>
      </Box>
      <Box render={<div {...stylex.props(styles.tools)} />}>
        <Button
          type="submit"
          form="save-definition"
          disabled={saving || activating}
        >
          {saving ? "Saving…" : "Save definition"}
        </Button>
        {children}
      </Box>
    </Box>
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
            placeholder="Article"
            name="label"
            value={label}
            onChange={onChangeLabel}
            required
          />
          <InstallationField
            label="Plural name"
            placeholder="Articles"
            name="plural"
            value={plural}
            onChange={onChangePlural}
            required
          />
          <InstallationField
            label="Post type key"
            placeholder="article"
            name="key"
            value={typeKey}
            onChange={onChangeKey}
            disabled={isEditing}
            required
          />
          <Stack>
            <Label htmlFor="type-kind">Entries</Label>
            <Select
              value={kind}
              onValueChange={onChangeKind}
              disabled={isEditing}
            >
              <SelectTrigger id="type-kind">
                <SelectValue>
                  {kind === "collection" ? "Many entries" : "One entry"}
                </SelectValue>
              </SelectTrigger>
              <SelectPopup>
                <SelectItem value="collection">
                  Many entries (collection)
                </SelectItem>
                <SelectItem value="singleton">One entry (singleton)</SelectItem>
              </SelectPopup>
            </Select>
          </Stack>
        </Box>
        <Text tone="muted" size="small">
          {isEditing
            ? "The post type key and entry limit are locked."
            : "We suggest the plural name and key as you type. You can change the key and entry limit until you save."}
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

function showFields() {
  const heading = document.getElementById("designer-fields")
  heading?.focus()
  heading?.scrollIntoView({ block: "start" })
}

function showPreview() {
  const heading = document.getElementById("designer-preview")
  heading?.focus()
  heading?.scrollIntoView({ block: "start" })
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
        <Heading
          render={
            <h2
              id="designer-preview"
              tabIndex={-1}
              {...stylex.props(styles.target)}
            >
              Live preview
            </h2>
          }
        />
        <Box render={<div {...stylex.props(styles.mobile)} />}>
          <Button variant="outline" size="sm" onClick={showFields}>
            <ArrowLeftIcon size={16} aria-hidden />
            Back to fields
          </Button>
        </Box>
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

function activationNotice({
  canActivate,
  dirty,
  active,
  blocked,
  drafts,
}: {
  canActivate: boolean
  dirty: boolean
  active: boolean
  blocked: boolean
  drafts: TypeOption[]
}) {
  if (!canActivate)
    return "Ask someone with activation permission to activate this definition."

  if (dirty) return "Save changes before activating."

  if (active) return "Current definition is active."

  if (blocked) return "Review incompatible changes before activating."

  if (drafts.length)
    return `This will also activate: ${drafts.map((item) => item.plural).join(", ")}.`

  return "Activation updates the entry form without publishing content."
}

function linkedDrafts(postType: PostType, availableTypes: TypeOption[] = []) {
  const targets = new Set(
    postType.fields.flatMap((field) =>
      field.kind === "relation" && field.constraints?.targetTypeKey
        ? [field.constraints.targetTypeKey]
        : [],
    ),
  )

  return availableTypes.filter(
    (item) =>
      item.draftRevisionId &&
      item.key !== postType.key &&
      targets.has(item.key),
  )
}

export function ActivationForm({
  postType,
  migrationPreview,
  dirty,
  saving,
  availableTypes,
}: {
  postType: PostType
  migrationPreview?: MigrationReport
  dirty: boolean
  saving: boolean
  availableTypes?: TypeOption[]
}) {
  const {
    props: { menuActivateTypes, menuManageCMS },
  } = usePage<{ menuActivateTypes?: boolean; menuManageCMS: boolean }>()

  const canActivate = menuActivateTypes ?? menuManageCMS

  const drafts = linkedDrafts(postType, availableTypes)

  const revisions = Object.fromEntries(
    drafts.map((item) => [item.key, item.draftRevisionId]),
  )

  const active = postType.candidateId === postType.activeId
  const blocked = migrationPreview?.compatible === false

  const notice = activationNotice({
    canActivate,
    dirty,
    active,
    blocked,
    drafts,
  })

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
          {drafts.length > 0 && (
            <input
              type="hidden"
              name="linkedRevisionsJson"
              value={JSON.stringify(revisions)}
            />
          )}
          <DefinitionActions
            saving={saving}
            dirty={dirty}
            activating={processing}
            notice={notice}
          >
            <Button
              type="submit"
              variant="outline"
              disabled={
                !canActivate ||
                processing ||
                saving ||
                dirty ||
                active ||
                blocked
              }
            >
              {processing ? "Activating…" : "Activate"}
            </Button>
          </DefinitionActions>
        </Stack>
      )}
    </Form>
  )
}

function describeField(field: Field) {
  if (field.kind !== "relation" || !field.constraints)
    return fieldKindLabel(field.kind)
  const { targetTypeKey, cardinality, inverseCardinality } = field.constraints

  const pattern = relationPatterns.find(
    (item) =>
      item.cardinality === cardinality &&
      item.inverseCardinality === inverseCardinality,
  )

  if (!targetTypeKey) return "Relation · Choose target"

  return `${pattern?.label ?? "Relation"} → ${targetTypeKey}`
}

export function DesignerFieldRow({
  item,
  index,
  count,
  locked,
  onEdit,
  onMove,
  onRemove,
}: {
  item: DesignerField
  index: number
  count: number
  locked: boolean
  onEdit: (item: DesignerField) => void
  onMove: (id: string, direction: number) => void
  onRemove: (id: string) => void
}) {
  const { field, localId } = item
  const name = field.label || "Untitled field"
  const edit = useEventCallback(() => onEdit(item))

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
          aria-label={`Field ${index + 1}: ${name}`}
          {...stylex.props(styles.field)}
        />
      }
    >
      <Box render={<div {...stylex.props(styles.rowHeader)} />}>
        <button
          type="button"
          id={`summary-${localId}`}
          aria-haspopup="dialog"
          aria-label={`Edit ${name}, ${describeField(field)}${field.required ? ", required" : ""}`}
          onClick={edit}
          {...stylex.props(styles.disclosure)}
        >
          <FieldIcon kind={field.kind} constraints={field.constraints} />
          <Box render={<span {...stylex.props(styles.fieldName)} />}>
            <strong>{name}</strong>
            <Box render={<span {...stylex.props(styles.meta)} />}>
              {describeField(field)}
              {field.required ? " · Required" : ""}
            </Box>
          </Box>
        </button>
        <Box render={<div {...stylex.props(styles.fieldActions)} />}>
          <Button
            id={`move-${localId}--1`}
            disabled={index === 0}
            title="Move up"
            aria-label={`Move up: ${name}`}
            onClick={moveUp}
            variant="ghost"
            size="icon-sm"
          >
            <ArrowUpIcon aria-hidden size={16} />
          </Button>
          <Button
            id={`move-${localId}-1`}
            disabled={index === count - 1}
            title="Move down"
            aria-label={`Move down: ${name}`}
            onClick={moveDown}
            variant="ghost"
            size="icon-sm"
          >
            <ArrowDownIcon aria-hidden size={16} />
          </Button>
          <Button
            disabled={locked}
            title="Remove field"
            aria-label={`Remove field: ${name}`}
            onClick={remove}
            variant="ghost"
            size="icon-sm"
          >
            <Trash2Icon aria-hidden size={16} />
          </Button>
        </Box>
      </Box>
    </Box>
  )
}

const emptyRelationConstraints: FieldConstraints = {}

const emptyCustomFields: CustomFieldRegistration[] = []

interface FieldEditorProps {
  companions?: TypeOption[]
  sourceKey: string
  sourceLabel: string
  sourcePlural: string
  editing: DesignerField | "new" | "relation"
  allFields: DesignerField[]
  availableTypes?: TypeOption[]
  relationPattern?: (typeof relationPatterns)[number] | null
  activeFields: Map<string, Field>
  customFields?: CustomFieldRegistration[]
  hasActiveType: boolean
  hasLocales: boolean
  onFinish: (item: DesignerField) => void
  onClose: () => void
}

function newField(kind: FieldKind): DesignerField {
  return {
    localId: nanoid(),
    field: { id: "", key: "", label: "", kind, required: false },
  }
}

export function FieldEditor(props: FieldEditorProps) {
  const { editing, onClose } = props

  const [draft, setDraft] = useState(() => {
    if (editing === "new") return null

    if (editing === "relation") {
      const item = newField("relation")
      const pattern = props.relationPattern ?? relationPatterns[0]
      item.field.constraints = {
        cardinality: pattern.cardinality,
        inverseCardinality: pattern.inverseCardinality,
        inverseKey: "",
      }

      return item
    }

    return editing
  })

  const choose = useEventCallback((kind: FieldKind) => {
    const item = newField(kind)

    if (kind === "relation")
      item.field.constraints = {
        cardinality: "one",
        inverseCardinality: "one",
        inverseKey: "",
      }
    setDraft(item)
    requestAnimationFrame(() =>
      document
        .getElementById(
          kind === "relation"
            ? `rel-target-${item.localId}`
            : `field-label-${item.localId}`,
        )
        ?.focus(),
    )
  })

  const changeOpen = useEventCallback((open: boolean) => {
    if (!open) onClose()
  })

  return (
    <Dialog open onOpenChange={changeOpen}>
      <DialogPopup
        wide
        frameTitle={
          <DialogTitle>
            {draft
              ? editing === "new" || editing === "relation"
                ? `Configure field · ${fieldKindLabel(draft.field.kind)}`
                : `Edit ${draft.field.label}`
              : `Choose a field type (${fieldKinds.length})`}
          </DialogTitle>
        }
      >
        {draft ? (
          <FieldSettings {...props} initial={draft} />
        ) : (
          <FieldPicker onChoose={choose} />
        )}
      </DialogPopup>
    </Dialog>
  )
}

function fieldPermissions(
  field: Field,
  activeField: Field | undefined,
  hasActiveType: boolean,
) {
  const locked = Boolean(activeField)

  const requiredLocked = locked
    ? !activeField?.required
    : hasActiveType && !field.required

  const uniqueLocked = locked && !activeField?.unique && field.kind !== "slug"

  const translatable =
    field.kind !== "password" &&
    (field.kind !== "relation" || !field.constraints?.inverseCardinality)

  return { requiredLocked, uniqueLocked, translatable }
}

function fieldComplete(field: Field) {
  if (!field.label.trim() || !field.key.trim()) return false

  if (field.kind !== "relation") return true

  const settings = field.constraints

  if (!settings?.targetTypeKey?.trim()) return false

  return !settings.inverseCardinality || Boolean(settings.inverseKey?.trim())
}

export function FieldSettings({
  initial,
  allFields,
  sourceKey,
  sourceLabel,
  sourcePlural,
  availableTypes: existing,
  companions,
  activeFields,
  customFields = emptyCustomFields,
  hasActiveType,
  hasLocales,
  onFinish,
}: FieldEditorProps & { initial: DesignerField }) {
  const [availableTypes] = useState(() => {
    const targets = [
      ...(existing ?? []),
      ...(companions ?? []).filter(
        (item) => !existing?.some((type) => type.key === item.key),
      ),
    ]

    if (!sourceKey || targets?.some((type) => type.key === sourceKey))
      return targets

    return [
      ...targets,
      {
        key: sourceKey,
        label: sourceLabel || sourceKey,
        plural: sourcePlural || sourceLabel || sourceKey,
      },
    ]
  })

  const { localId } = initial
  const activeField = activeFields.get(initial.field.id)
  const [field, setField] = useState(initial.field)

  const [siblings] = useState(() =>
    allFields.filter((item) => item.localId !== localId),
  )

  const duplicateKey = siblings.some(
    (item) => item.field.key === field.key && field.key !== "",
  )

  const finish = useEventCallback(() => onFinish({ localId, field }))

  const [keyEdited, setKeyEdited] = useState(Boolean(initial.field.key))
  const locked = Boolean(activeField)

  const { requiredLocked, uniqueLocked, translatable } = fieldPermissions(
    field,
    activeField,
    hasActiveType,
  )

  const patchField = useEventCallback((change: Partial<Field>) => {
    setField((current) => ({ ...current, ...change }))
  })

  const patchRelation = useEventCallback((patch: Partial<FieldConstraints>) => {
    const target = availableTypes?.find(
      (item) => item.key === patch.targetTypeKey,
    )

    const constraints = { ...field.constraints, ...patch }

    if (target && constraints.inverseCardinality && !constraints.inverseKey)
      constraints.inverseKey =
        target.key === sourceKey ? "linked_from" : sourceKey

    const label =
      target && !field.label.trim()
        ? target.key === sourceKey
          ? `Related ${target.plural}`
          : target.label
        : field.label

    patchField({
      label,
      key: keyEdited ? field.key : suggestKey(label),
      constraints,
    })
  })

  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      patchField({
        label: event.target.value,
        ...(!keyEdited && { key: suggestKey(event.target.value) }),
      })
    },
  )

  const changeKey = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    setKeyEdited(true)
    patchField({ key: event.target.value })
  })

  const changeKind = useEventCallback((value: FieldKind | null) => {
    if (value !== null)
      patchField({
        kind: value,
        customField: value === field.kind ? field.customField : undefined,
        booleanDefault: undefined,
        constraints:
          value === "relation"
            ? { cardinality: "one", inverseCardinality: "one", inverseKey: "" }
            : undefined,
        localized:
          value === "relation" || value === "password"
            ? undefined
            : field.localized,
        unique: undefined,
      })
  })

  const changeBooleanDefault = useEventCallback((value: string | null) => {
    patchField({
      booleanDefault:
        value === "Yes" ? true : value === "No" ? false : undefined,
    })
  })

  const changeRequired = useEventCallback((required: boolean) => {
    patchField({ required })
  })

  const changeLocalized = useEventCallback((localized: boolean) => {
    patchField({ localized: localized || undefined })
  })

  return (
    <>
      <DialogPanel>
        <Stack>
          {field.kind === "relation" && (
            <RelationConstraints
              sourceLabel={sourceLabel}
              localId={localId}
              field={field}
              constraints={field.constraints ?? emptyRelationConstraints}
              availableTypes={availableTypes}
              locked={locked}
              onPatch={patchRelation}
            />
          )}
          <Box render={<div {...stylex.props(styles.inputs)} />}>
            <Stack>
              <Label htmlFor={`field-label-${localId}`}>Field label</Label>
              <Input
                id={`field-label-${localId}`}
                placeholder="e.g. Author"
                value={field.label}
                onChange={changeLabel}
              />
            </Stack>
            <Stack>
              <Label htmlFor={`field-key-${localId}`}>Field key</Label>
              <Input
                id={`field-key-${localId}`}
                aria-invalid={duplicateKey}
                aria-describedby={duplicateKey ? "duplicate-key" : undefined}
                placeholder="author"
                value={field.key}
                disabled={locked}
                onChange={changeKey}
              />
              {duplicateKey && (
                <Text id="duplicate-key" role="alert">
                  This key is in use. Choose another key.
                </Text>
              )}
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
          <CustomFieldSelect
            localId={localId}
            field={field}
            registrations={customFields}
            locked={locked}
            onUpdate={patchField}
          />
          <HStack>
            <Checkbox
              id={`required-${localId}`}
              checked={field.required}
              disabled={requiredLocked}
              onCheckedChange={changeRequired}
            />
            <Label htmlFor={`required-${localId}`}>Required</Label>
            {field.kind === "boolean" && (
              <Stack>
                <Label htmlFor={`default-${localId}`}>Default value</Label>
                <Select
                  value={
                    field.booleanDefault === undefined
                      ? "No default"
                      : field.booleanDefault
                        ? "Yes"
                        : "No"
                  }
                  onValueChange={changeBooleanDefault}
                >
                  <SelectTrigger id={`default-${localId}`}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectPopup>
                    <SelectItem value="No default">No default</SelectItem>
                    <SelectItem value="Yes">Yes</SelectItem>
                    <SelectItem value="No">No</SelectItem>
                  </SelectPopup>
                </Select>
              </Stack>
            )}
          </HStack>
          {hasLocales && translatable && (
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
          <details
            open={
              isChoiceKind(field.kind) ||
              ["group", "repeater", "flexible", "computed", "slug"].includes(
                field.kind,
              )
            }
          >
            <summary {...stylex.props(styles.summary)}>
              Field options and validation
            </summary>
            <Box render={<div {...stylex.props(styles.inset)} />}>
              <FieldConstraintSettings
                localId={localId}
                field={field}
                allFields={siblings}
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
        </Stack>
      </DialogPanel>
      <DialogFooter>
        <DialogClose render={<Button variant="outline" />}>Cancel</DialogClose>
        <Button
          disabled={duplicateKey || !fieldComplete(field)}
          onClick={finish}
        >
          Finish
        </Button>
      </DialogFooter>
    </>
  )
}

const groups: { title: string; icon: typeof TypeIcon; kinds: FieldKind[] }[] = [
  {
    title: "Relations and media",
    icon: ImageIcon,
    kinds: ["relation", "media", "map"],
  },
  {
    title: "Text and links",
    icon: TypeIcon,
    kinds: [
      "text",
      "textarea",
      "markdown",
      "richtext",
      "email",
      "password",
      "url",
      "slug",
    ],
  },
  {
    title: "Numbers and dates",
    icon: HashIcon,
    kinds: [
      "integer",
      "bigint",
      "decimal",
      "float",
      "money",
      "measurement",
      "date",
      "time",
      "datetime",
    ],
  },
  {
    title: "Choices",
    icon: ListChecksIcon,
    kinds: [
      "boolean",
      "select",
      "multiselect",
      "radio",
      "checkbox_group",
      "color",
    ],
  },

  {
    title: "Structured data",
    icon: LayersIcon,
    kinds: ["group", "repeater", "flexible", "json", "computed"],
  },
]

export function FieldPicker({
  onChoose,
}: {
  onChoose: (kind: FieldKind) => void
}) {
  const [query, setQuery] = useState("")

  const filter = useEventCallback((event: ChangeEvent<HTMLInputElement>) =>
    setQuery(event.target.value),
  )

  const search = query.trim().toLowerCase()

  const matches = groups.flatMap((group) => {
    const kinds = group.kinds.filter((kind) =>
      `${group.title} ${fieldKindLabel(kind)} ${kind}`
        .toLowerCase()
        .includes(search),
    )

    return kinds.length ? [{ ...group, kinds }] : []
  })

  const select = useEventCallback((event: MouseEvent<HTMLButtonElement>) => {
    const kind = fieldKinds.find(
      (option) => option.value === event.currentTarget.value,
    )

    if (kind) onChoose(kind.value)
  })

  return (
    <DialogPanel>
      <Stack>
        <Input
          type="search"
          aria-label="Search field types"
          placeholder="Search field types"
          value={query}
          onChange={filter}
        />
        {matches.length === 0 && (
          <output>No matching fields. Try another name.</output>
        )}
        {matches.map((group) => (
          <Stack key={group.title}>
            <Text size="small" tone="muted">
              <IconLabel>
                <group.icon aria-hidden size={14} /> {group.title} ·{" "}
                {group.kinds.length}
              </IconLabel>
            </Text>
            <Box render={<div {...stylex.props(styles.choices)} />}>
              {group.kinds.map((kind) => (
                <Button
                  key={kind}
                  value={kind}
                  variant="outline"
                  onClick={select}
                >
                  <FieldIcon kind={kind} />
                  {fieldKindLabel(kind)}
                </Button>
              ))}
            </Box>
          </Stack>
        ))}
      </Stack>
    </DialogPanel>
  )
}

const styles = stylex.create({
  tools: { display: "flex", gap: "0.5rem", flexWrap: "wrap" },
  choices: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%, 12rem),1fr))",
    gap: "0.5rem",
  },
  target: { scrollMarginBlockStart: "6rem" },
  mobile: {
    display: { default: "block", "@media (min-width: 1152px)": "none" },
  },
  desktop: {
    display: { default: "none", "@media (min-width: 1152px)": "block" },
  },
  stickyActions: {
    position: "sticky",
    bottom: "max(0.75rem, env(safe-area-inset-bottom))",
    zIndex: 2,
  },
  saveBar: {
    backgroundColor: tokens["--background"],
    borderColor: tokens["--border"],
    borderWidth: 1,
    borderStyle: "solid",
    borderRadius: "calc(var(--radius) + 0.5rem)",
    padding: {
      default: "0.75rem",
      "@media (min-width: 640px)": "1rem 1.25rem",
    },
    gap: "0.625rem",
  },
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
  rowHeader: { display: "flex", gap: "0.25rem", alignItems: "center" },
  disclosure: {
    display: "grid",
    gridTemplateColumns: "auto 1fr",
    alignItems: "center",
    gap: "0.5rem",
    flexGrow: 1,
    minInlineSize: 0,
    minBlockSize: "2.75rem",
    cursor: "pointer",
    textAlign: "start",
    color: tokens["--foreground"],
    borderRadius: tokens["--radius"],
    backgroundColor: { default: "transparent", ":hover": tokens["--muted"] },
    scrollMarginBlock: "6rem",
  },
  fieldName: {
    display: "flex",
    flexWrap: "wrap",
    columnGap: "0.75rem",
    alignItems: "center",
    overflowWrap: "anywhere",
    fontSize: "0.9375rem",
  },
  meta: { fontSize: "0.8125rem", color: tokens["--muted-foreground"] },
  fieldActions: {
    display: "flex",
  },
  field: {
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    paddingBlock: "0.375rem",
    paddingInline: "0.75rem",
    minInlineSize: 0,
  },
})
