import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"
import { useRef, useState } from "react"

import type {
  EditorialComment,
  EditorialReview,
  Entry,
  EntryRevision,
  Field,
  FieldValue,
  InverseReference,
  MediaAsset,
  PostType,
  RelationOption,
  TaxonomyWithTerms,
} from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { FieldControl } from "@/components/fields/field-control"
import { focusInvalidInstallationField } from "@/components/installation-layout"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { UnsavedChanges } from "@/components/unsaved-changes"
import { useDraftAutosave } from "@/hooks/use-draft-autosave"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { isFieldVisible } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import type { InverseRelation } from "./inverse-relations-panel"

import { EditorialWorkflowPanel } from "./editorial-panel"
import { InverseRelationsPanel } from "./inverse-relations-panel"
import { PublishBar } from "./publish-bar"
import { RevisionsPanel } from "./revisions-panel"
import { EntryTermsPanel } from "./terms-panel"

const emptyTermIds: string[] = []

const emptyComments: EditorialComment[] = []

function tabName(field: Field): string {
  const trimmed = field.tab?.trim() ?? ""

  return trimmed.length > 0 ? trimmed : "General"
}

function collectTabs(fields: Field[]): string[] {
  const hasExplicitTab = fields.some((field) => Boolean(field.tab?.trim()))

  if (!hasExplicitTab) return []

  const tabs: string[] = []
  const seen = new Set<string>()

  for (const field of fields) {
    const name = tabName(field)

    if (!seen.has(name)) {
      seen.add(name)
      tabs.push(name)
    }
  }

  return tabs
}

function fieldHasError(field: Field, errors: Record<string, string>): boolean {
  if (field.key in errors) return true

  const prefix = `${field.key}.`

  return Object.keys(errors).some((key) => key.startsWith(prefix))
}

function initialEntryValues(
  postType: PostType,
  entry?: Entry,
): Record<string, FieldValue> {
  if (entry) return entry.values

  return Object.fromEntries(
    postType.fields
      .filter((field) => field.kind === "boolean")
      .map((field) => [field.id, false]),
  )
}

function resolveEditorLocale(postType: PostType, entry?: Entry) {
  const currentLocale = entry?.locale ?? postType.defaultLocale ?? ""
  const hasLocales = Boolean(postType.locales?.length)

  return {
    currentLocale,
    isNonDefaultLocale:
      hasLocales && currentLocale !== (postType.defaultLocale ?? ""),
  }
}

function entryEditHref(base: string, entry?: Entry, locale?: string): string {
  if (!entry) return base

  return locale
    ? `${base}/${entry.id}/edit?locale=${encodeURIComponent(locale)}`
    : `${base}/${entry.id}/edit`
}

export function EntryEditor({
  postType,
  entry,
  relationOptions,
  mediaAssets,
  inverseReferences,
  inverseRelations,
  revisions,
  taxonomies,
  assignedTermIds,
  editorialReview,
  editorialComments,
}: {
  postType: PostType
  entry?: Entry
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
  inverseReferences?: InverseReference[]
  inverseRelations?: InverseRelation[]
  revisions?: EntryRevision[]
  taxonomies?: TaxonomyWithTerms[]
  assignedTermIds?: string[]
  editorialReview?: EditorialReview
  editorialComments?: EditorialComment[]
}) {
  const [values, setValues] = useState<Record<string, FieldValue>>(() =>
    initialEntryValues(postType, entry),
  )

  const valuesRef = useRef(values)
  const tabs = collectTabs(postType.fields)
  const [activeTab, setActiveTab] = useState<string>(() => tabs[0] ?? "")
  const base = `/dashboard/content/${postType.id}`

  const { currentLocale, isNonDefaultLocale } = resolveEditorLocale(
    postType,
    entry,
  )

  const autosave = useDraftAutosave({
    base,
    postType,
    entry,
    currentLocale,
    computeDiff: entryChanges,
  })

  const baselineEntry = entry
    ? { ...entry, values: autosave.savedValues }
    : undefined

  const { changes, clear } = entryChanges(
    postType.fields,
    values,
    baselineEntry,
  )

  const dirty = Object.keys(changes).length > 0 || clear.length > 0

  const changeValue = useEventCallback((id: string, value: FieldValue) => {
    const next = { ...valuesRef.current, [id]: value }

    valuesRef.current = next
    setValues(next)
    autosave.schedule(next)
  })

  const copyUnsavedChanges = useEventCallback(() => {
    autosave.markCopied(valuesRef.current)
  })

  const selectTab = useEventCallback((name: string) => {
    setActiveTab(name)
  })

  const handleFormError = useEventCallback((errors: Record<string, string>) => {
    const failingField = postType.fields.find((field) =>
      fieldHasError(field, errors),
    )

    if (tabs.length > 0 && failingField) setActiveTab(tabName(failingField))

    focusInvalidInstallationField()
  })

  const currentTab = tabs.includes(activeTab) ? activeTab : (tabs[0] ?? "")
  const pageTitle = entry ? `Edit ${postType.label}` : `New ${postType.label}`
  const formAction = entry ? `${base}/${entry.id}` : base
  const formMethod = entry ? "patch" : "post"
  const reloadHref = entryEditHref(base, entry, currentLocale)

  return (
    <UnsavedChanges dirty={dirty}>
      <Workspace title={pageTitle}>
        <EntryHeader
          base={base}
          postType={postType}
          entry={entry}
          currentLocale={currentLocale}
        />
        {entry && (
          <PublishBar
            base={base}
            currentLocale={currentLocale}
            dirty={dirty}
            draftId={autosave.draftId}
            entry={entry}
            postType={postType}
          />
        )}
        {entry && autosave.status !== "idle" && (
          <AutosaveNotice
            note={autosave.note}
            onCopy={copyUnsavedChanges}
            reloadHref={reloadHref}
            status={autosave.status}
          />
        )}
        <Form
          action={formAction}
          method={formMethod}
          onError={handleFormError}
          onStart={autosave.cancel}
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
                value={autosave.draftId}
              />
              <input
                type="hidden"
                name="operationId"
                value={autosave.operationId}
              />
              <input type="hidden" name="locale" value={currentLocale} />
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
              {tabs.length > 0 && (
                <EntryTabBar
                  tabs={tabs}
                  activeTab={currentTab}
                  fields={postType.fields}
                  errors={errors}
                  onSelect={selectTab}
                />
              )}
              <EntryFieldsList
                fields={postType.fields}
                values={values}
                errors={errors}
                tabs={tabs}
                currentTab={currentTab}
                defaultLocale={postType.defaultLocale}
                isNonDefaultLocale={isNonDefaultLocale}
                relationOptions={relationOptions}
                mediaAssets={mediaAssets}
                onChange={changeValue}
              />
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
          <EntryFooterPanels
            assignedTermIds={assignedTermIds}
            base={base}
            currentLocale={currentLocale}
            dirty={dirty}
            draftId={autosave.draftId}
            editorialComments={editorialComments}
            editorialReview={editorialReview}
            entry={entry}
            inverseReferences={inverseReferences}
            inverseRelations={inverseRelations}
            postType={postType}
            revisions={revisions}
            taxonomies={taxonomies}
          />
        )}
      </Workspace>
    </UnsavedChanges>
  )
}

export function EntryFooterPanels({
  base,
  currentLocale,
  postType,
  entry,
  draftId,
  dirty,
  inverseReferences,
  inverseRelations,
  revisions,
  taxonomies,
  assignedTermIds,
  editorialReview,
  editorialComments,
}: {
  base: string
  currentLocale: string
  postType: PostType
  entry: Entry
  draftId: string
  dirty: boolean
  inverseReferences?: InverseReference[]
  inverseRelations?: InverseRelation[]
  revisions?: EntryRevision[]
  taxonomies?: TaxonomyWithTerms[]
  assignedTermIds?: string[]
  editorialReview?: EditorialReview
  editorialComments?: EditorialComment[]
}) {
  return (
    <>
      <EntryActionsBar
        base={base}
        postType={postType}
        entry={entry}
        draftId={draftId}
        dirty={dirty}
      />
      {editorialReview && (
        <EditorialWorkflowPanel
          base={base}
          comments={editorialComments ?? emptyComments}
          currentLocale={currentLocale}
          entryId={entry.id}
          review={editorialReview}
        />
      )}
      {taxonomies && taxonomies.length > 0 && (
        <EntryTermsPanel
          key={(assignedTermIds ?? emptyTermIds).join(",")}
          assignedTermIds={assignedTermIds ?? emptyTermIds}
          base={base}
          currentLocale={currentLocale}
          entryId={entry.id}
          taxonomies={taxonomies}
        />
      )}
      {inverseRelations && inverseRelations.length > 0 && (
        <InverseRelationsPanel
          base={base}
          entryId={entry.id}
          relations={inverseRelations}
        />
      )}
      {inverseReferences && inverseReferences.length > 0 && (
        <InverseReferencesPanel
          label={postType.label}
          references={inverseReferences}
        />
      )}
      {revisions && revisions.length > 0 && (
        <RevisionsPanel
          base={base}
          dirty={dirty}
          draftId={draftId}
          entry={entry}
          postType={postType}
          revisions={revisions}
        />
      )}
    </>
  )
}

export function AutosaveNotice({
  status,
  note,
  reloadHref,
  onCopy,
}: {
  status: "saving" | "saved" | "conflict" | "error"
  note: string
  reloadHref: string
  onCopy: () => void
}) {
  if (status === "conflict") {
    return (
      <Box render={<div role="alert" {...stylex.props(styles.conflict)} />}>
        <Stack>
          <Text tone="destructive">
            {note || "Another save updated this draft."} Your unsaved edits are
            still in the form.
          </Text>
          <Box render={<div {...stylex.props(styles.actions)} />}>
            <Button type="button" size="sm" variant="outline" onClick={onCopy}>
              Copy unsaved edits
            </Button>
            <Button
              size="sm"
              variant="outline"
              render={<Link href={reloadHref} />}
            >
              Reload latest draft
            </Button>
          </Box>
        </Stack>
      </Box>
    )
  }

  const label =
    status === "saving"
      ? "Autosaving draft..."
      : status === "saved"
        ? `Draft autosaved${note ? ` at ${note}` : "."}`
        : note

  return (
    <Text
      role={status === "error" ? "alert" : "status"}
      size="small"
      tone={status === "error" ? "destructive" : "muted"}
    >
      {label}
    </Text>
  )
}

export function EntryHeader({
  base,
  postType,
  entry,
  currentLocale,
}: {
  base: string
  postType: PostType
  entry?: Entry
  currentLocale: string
}) {
  const isSingleton = postType.kind === "singleton"

  return (
    <>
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
      {entry && postType.locales && postType.locales.length > 0 && (
        <LocaleSwitcher
          base={base}
          postType={postType}
          entry={entry}
          currentLocale={currentLocale}
        />
      )}
    </>
  )
}

export function EntryActionsBar({
  base,
  postType,
  entry,
  draftId,
  dirty,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
  dirty: boolean
}) {
  const isSingleton = postType.kind === "singleton"
  const isTrashed = entry.status === "in_trash"

  return (
    <Box render={<div {...stylex.props(styles.actions)} />}>
      {!isSingleton && entry.status === "draft" && (
        <EntryAction
          base={base}
          postType={postType}
          entry={entry}
          draftId={draftId}
          action="duplicates"
          label="Duplicate"
          disabled={dirty}
        />
      )}
      <EntryAction
        base={base}
        postType={postType}
        entry={entry}
        draftId={draftId}
        action={isTrashed ? "restore" : "trash"}
        label={isTrashed ? "Restore" : "Move to trash"}
        disabled={dirty}
      />
    </Box>
  )
}

export function LocaleSwitcher({
  base,
  postType,
  entry,
  currentLocale,
}: {
  base: string
  postType: PostType
  entry: Entry
  currentLocale: string
}) {
  const available = new Set(entry.availableLocales ?? [])

  return (
    <Box
      render={
        <nav aria-label="Content locales" {...stylex.props(styles.actions)} />
      }
    >
      {(postType.locales ?? []).map((code) => {
        const isDefault = code === postType.defaultLocale
        const hasDraft = available.has(code)
        const suffix = isDefault ? " (default)" : hasDraft ? "" : " (new)"

        return (
          <Button
            key={code}
            variant={code === currentLocale ? "secondary" : "outline"}
            render={
              <Link
                href={`${base}/${entry.id}/edit?locale=${encodeURIComponent(code)}`}
                aria-current={code === currentLocale ? "page" : undefined}
                {...stylex.props(styles.button)}
              />
            }
          >
            {code}
            {suffix}
          </Button>
        )
      })}
    </Box>
  )
}

export function EntryFieldsList({
  fields,
  values,
  errors,
  tabs,
  currentTab,
  defaultLocale,
  isNonDefaultLocale,
  relationOptions,
  mediaAssets,
  onChange,
}: {
  fields: Field[]
  values: Record<string, FieldValue>
  errors: Record<string, string>
  tabs: string[]
  currentTab: string
  defaultLocale?: string
  isNonDefaultLocale: boolean
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
  onChange: (id: string, value: FieldValue) => void
}) {
  const byKey = new Map(fields.map((item) => [item.key, item]))

  return (
    <>
      {fields.map((field) => {
        if (!isFieldVisible(field, fields, values)) return null

        if (tabs.length > 0 && tabName(field) !== currentTab) return null

        const sourceKey =
          field.kind === "slug" ? field.constraints?.sourceKey : undefined

        const sourceField = sourceKey ? byKey.get(sourceKey) : undefined
        const sourceRaw = sourceField ? values[sourceField.id] : undefined

        const sourceValue =
          sourceRaw != null && !(sourceRaw instanceof Object)
            ? `${sourceRaw}`
            : undefined

        const lockedShared = isNonDefaultLocale && !field.localized

        return (
          <EntryField
            key={field.id}
            field={field}
            value={values[field.id]}
            error={errors[field.key]}
            allErrors={errors}
            relationOptions={relationOptions}
            mediaAssets={mediaAssets}
            sourceValue={sourceValue}
            lockedShared={lockedShared}
            defaultLocale={defaultLocale}
            onChange={onChange}
          />
        )
      })}
    </>
  )
}

export function InverseReferencesPanel({
  label,
  references,
}: {
  label: string
  references: InverseReference[]
}) {
  return (
    <Box render={<section {...stylex.props(styles.inversePanel)} />}>
      <Stack>
        <Heading render={<h2>Referenced by</h2>} />
        <Text tone="muted" size="small">
          Draft entries that link to this {label.toLowerCase()}.
        </Text>
        <Stack>
          {references.map((ref) => (
            <Button
              key={ref.documentId}
              variant="outline"
              render={
                <Link
                  href={`/dashboard/content/${ref.typeId}/${ref.documentId}/edit`}
                  {...stylex.props(styles.button)}
                />
              }
            >
              {ref.title || "Untitled"} ({ref.typePlural})
            </Button>
          ))}
        </Stack>
      </Stack>
    </Box>
  )
}

export function EntryAction({
  base,
  postType,
  entry,
  draftId,
  action,
  label,
  disabled,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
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
          <input type="hidden" name="expectedDraft" value={draftId} />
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

export function EntryTabBar({
  tabs,
  activeTab,
  fields,
  errors,
  onSelect,
}: {
  tabs: string[]
  activeTab: string
  fields: Field[]
  errors: Record<string, string>
  onSelect: (tab: string) => void
}) {
  return (
    <Box
      render={
        <div
          role="tablist"
          aria-label="Form sections"
          {...stylex.props(styles.actions)}
        />
      }
    >
      {tabs.map((tab) => {
        const hasError = fields.some(
          (field) => tabName(field) === tab && fieldHasError(field, errors),
        )

        return (
          <EntryTabButton
            key={tab}
            tab={tab}
            active={tab === activeTab}
            hasError={hasError}
            onSelect={onSelect}
          />
        )
      })}
    </Box>
  )
}

export function EntryTabButton({
  tab,
  active,
  hasError,
  onSelect,
}: {
  tab: string
  active: boolean
  hasError: boolean
  onSelect: (tab: string) => void
}) {
  const handleSelect = useEventCallback(() => onSelect(tab))

  return (
    <Button
      role="tab"
      aria-selected={active}
      variant={active ? "secondary" : "outline"}
      onClick={handleSelect}
      render={<button {...stylex.props(styles.button)} />}
    >
      {tab}
      {hasError ? " (!)" : ""}
    </Button>
  )
}

export function EntryField({
  field,
  value,
  error,
  allErrors,
  relationOptions,
  mediaAssets,
  sourceValue,
  lockedShared,
  defaultLocale,
  onChange,
}: {
  field: Field
  value: FieldValue | undefined
  error?: string
  allErrors?: Record<string, string>
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
  sourceValue?: string
  lockedShared?: boolean
  defaultLocale?: string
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
        allErrors={allErrors}
        errorPath={field.key}
        relationOptions={relationOptions}
        mediaAssets={mediaAssets}
        sourceValue={sourceValue}
        preview={lockedShared}
        onChange={change}
      />
      {lockedShared && (
        <Text tone="muted" size="small">
          Shared field — edit in default locale ({defaultLocale}).
        </Text>
      )}
      {!field.required &&
        field.kind !== "computed" &&
        !lockedShared &&
        value != null && (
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
  conflict: {
    borderColor: tokens["--destructive"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "0.75rem 1rem",
    maxInlineSize: "48rem",
  },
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
  inversePanel: {
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 4)`,
    maxInlineSize: "48rem",
  },
})
