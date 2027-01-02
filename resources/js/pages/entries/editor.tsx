import type { ChangeEvent, ComponentProps, ReactNode } from "react"

import { Form, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { ArrowLeftIcon, SaveIcon } from "lucide-react"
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
  PendingReleaseSummary,
  PostType,
  RelationOption,
  RenderedDocument,
  ReviewStage,
  ReviewWorkflow,
  StaffAssignee,
} from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { FieldControl } from "@/components/fields/field-control"
import { focusInvalidInstallationField } from "@/components/installation-layout"
import { RenderedDocumentView } from "@/components/rendered-document"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { UnsavedChanges } from "@/components/unsaved-changes"
import { useDraftAutosave } from "@/hooks/use-draft-autosave"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { fetchLivePreview } from "@/lib/editorial-api"
import { isFieldVisible } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import type { InverseRelation } from "./inverse-relations-panel"

import { EditorialWorkflowPanel } from "./editorial-panel"
import { InverseRelationsPanel } from "./inverse-relations-panel"
import { AddToReleaseForm, PublishActionForm, PublishBar } from "./publish-bar"
import { RevisionsPanel } from "./revisions-panel"
import { TranslationJobsPanel } from "./translation-jobs-panel"

const emptyComments: EditorialComment[] = []

function tabName(field: Field): string {
  const trimmed = field.tab?.trim() ?? ""

  return trimmed.length > 0 ? trimmed : "General"
}

function collectTabs(fields: Field[]): string[] {
  const hasExplicitTab = fields.some(
    (field) => field.tab?.trim() && field.tab !== "SEO",
  )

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
  readOnlyFieldIds: string[],
  entry?: Entry,
): Record<string, FieldValue> {
  if (entry) return entry.values

  const readOnly = new Set(readOnlyFieldIds)

  return Object.fromEntries(
    postType.fields
      .filter((field) => field.kind === "boolean" && !readOnly.has(field.id))
      .map((field) => [
        field.id,
        field.booleanDefault ?? (field.required ? false : null),
      ]),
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

interface EntryEditorProps {
  postType: PostType
  entry?: Entry
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
  inverseReferences?: InverseReference[]
  inverseRelations?: InverseRelation[]
  revisions?: EntryRevision[]
  editorialReview?: EditorialReview
  editorialComments?: EditorialComment[]
  editorialWorkflow?: ReviewWorkflow | null
  editorialStages?: ReviewStage[]
  assignableStaff?: StaffAssignee[]
  pendingReleases?: PendingReleaseSummary[]
}

interface PasswordChanges {
  dirty: boolean
  resetPasswords: () => void
  submitChanges: NonNullable<ComponentProps<typeof Form>["transform"]>
  changePassword: (id: string, value: FieldValue) => boolean
}

// Keep password edits out of autosave, preview and clipboard data.
export function usePasswordChanges(
  fields: Field[],
  changes: Record<string, FieldValue>,
  clear: string[],
): PasswordChanges {
  const [passwords, setPasswords] = useState<Record<string, FieldValue>>({})

  const dirty = [
    Object.keys(changes).length,
    clear.length,
    ...Object.values(passwords),
  ].some(Boolean)

  const resetPasswords = useEventCallback(() => setPasswords({}))

  const submitChanges: NonNullable<ComponentProps<typeof Form>["transform"]> =
    useEventCallback((data) => {
      return {
        ...data,
        changesJson: JSON.stringify({ ...changes, ...passwords }),
      }
    })

  const changePassword = useEventCallback((id: string, value: FieldValue) => {
    if (!fields.some((field) => field.id === id && field.kind === "password"))
      return false

    setPasswords((current) => ({ ...current, [id]: value }))

    return true
  })

  return { dirty, resetPasswords, submitChanges, changePassword }
}

export function EntryEditor({
  postType,
  entry,
  relationOptions,
  mediaAssets,
  inverseReferences,
  inverseRelations,
  revisions,
  editorialReview,
  editorialComments,
  editorialWorkflow,
  editorialStages,
  assignableStaff,
  pendingReleases,
}: EntryEditorProps) {
  const {
    props: { readOnlyFieldIds, contentActions },
  } = usePage<{ readOnlyFieldIds: string[]; contentActions?: string[] }>()

  const canSave = contentActions?.includes(entry ? "update" : "create") ?? true
  const canPublish = contentActions?.includes("publish") ?? true
  const canUpdate = contentActions?.includes("update") ?? true

  const [values, setValues] = useState<Record<string, FieldValue>>(() =>
    initialEntryValues(postType, readOnlyFieldIds, entry),
  )

  const [livePreviewOpen, setLivePreviewOpen] = useState(false)
  const [liveDoc, setLiveDoc] = useState<RenderedDocument | null>(null)
  const [liveError, setLiveError] = useState("")

  const [liveStatus, setLiveStatus] = useState<"idle" | "loading" | "ready">(
    "idle",
  )

  const liveOpenRef = useRef(false)

  const valuesRef = useRef(values)
  const tabs = collectTabs(postType.fields)
  const [activeTab, setActiveTab] = useState<string>(() => tabs[0] ?? "")
  const base = `/dashboard/content/${postType.id}`

  const { currentLocale, isNonDefaultLocale } = resolveEditorLocale(
    postType,
    entry,
  )

  const refreshLivePreview = useEventCallback(async (revisionId: string) => {
    if (!entry || !revisionId) return
    setLiveStatus("loading")
    setLiveError("")
    const query = new URLSearchParams({ revision: revisionId })

    if (currentLocale) query.set("locale", currentLocale)

    const doc = await fetchLivePreview(
      `${base}/${entry.id}/preview/live?${query.toString()}`,
    )

    setLiveStatus("ready")

    if (!doc) {
      setLiveError("Live preview expired or unavailable. Reload to refresh.")

      return
    }

    setLiveDoc(doc)
  })

  const autosave = useDraftAutosave({
    base,
    postType,
    entry,
    currentLocale,
    computeDiff: entryChanges,
    onSaved: (nextDraftId) => {
      if (liveOpenRef.current) void refreshLivePreview(nextDraftId)
    },
  })

  const toggleLivePreview = useEventCallback(() => {
    const next = !liveOpenRef.current
    liveOpenRef.current = next
    setLivePreviewOpen(next)

    if (next) void refreshLivePreview(autosave.draftId)
  })

  const handleRefreshLivePreview = useEventCallback(() => {
    void refreshLivePreview(autosave.draftId)
  })

  const baselineEntry = entry
    ? { ...entry, values: autosave.savedValues }
    : undefined

  const { changes, clear } = entryChanges(
    postType.fields,
    values,
    baselineEntry,
  )

  const { dirty, resetPasswords, submitChanges, changePassword } =
    usePasswordChanges(postType.fields, changes, clear)

  const changeValue = useEventCallback((id: string, value: FieldValue) => {
    if (changePassword(id, value)) return

    const next = { ...valuesRef.current, [id]: value }

    valuesRef.current = next
    setValues(next)

    if (canSave) autosave.schedule(next)
  })

  const allowSave = useEventCallback(() => canSave)

  const cancelInvalidJsonSave = useEventCallback(
    (event: ChangeEvent<HTMLFormElement>) => {
      if (event.currentTarget.querySelector("[data-json-field]:invalid"))
        autosave.cancel()
    },
  )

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
      <Workspace
        narrow
        title={pageTitle}
        actions={
          <EntryHeader
            base={base}
            postType={postType}
            entry={entry}
            currentLocale={currentLocale}
          />
        }
      >
        <EntryPublication
          base={base}
          postType={postType}
          entry={entry}
          currentLocale={currentLocale}
          dirty={dirty}
          canPublish={canPublish}
          canUpdate={canUpdate}
          contentActions={contentActions}
          pendingReleases={pendingReleases}
          autosave={autosave}
          livePreviewOpen={livePreviewOpen}
          liveDoc={liveDoc}
          liveError={liveError}
          liveStatus={liveStatus}
          onToggleLivePreview={toggleLivePreview}
          onRefreshLivePreview={handleRefreshLivePreview}
          onCopyUnsavedChanges={copyUnsavedChanges}
          reloadHref={reloadHref}
        />
        <Form
          action={formAction}
          method={formMethod}
          onBefore={allowSave}
          onChange={cancelInvalidJsonSave}
          onError={handleFormError}
          onStart={autosave.cancel}
          onSuccess={resetPasswords}
          transform={submitChanges}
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
                readOnlyFieldIds={readOnlyFieldIds}
                readOnly={!canSave}
                availableLocales={entry?.availableLocales}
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
              <Box render={<div {...stylex.props(styles.saveBar)} />}>
                <Text size="small" tone="muted">
                  {dirty
                    ? "Unsaved changes"
                    : "Saving a draft keeps changes private."}
                </Text>
                <Button
                  type="submit"
                  disabled={
                    !canSave || processing || entry?.status === "in_trash"
                  }
                >
                  <SaveIcon size={16} aria-hidden />
                  {processing ? "Saving…" : "Save draft"}
                </Button>
              </Box>
            </Box>
          )}
        </Form>
        {entry && (
          <EntryFooterPanels
            assignableStaff={assignableStaff}
            base={base}
            currentLocale={currentLocale}
            dirty={dirty}
            draftId={autosave.draftId}
            editorialComments={editorialComments}
            editorialReview={editorialReview}
            editorialStages={editorialStages}
            editorialWorkflow={editorialWorkflow}
            entry={entry}
            inverseReferences={inverseReferences}
            inverseRelations={inverseRelations}
            postType={postType}
            revisions={revisions}
          />
        )}
      </Workspace>
    </UnsavedChanges>
  )
}

export function EntryPublication({
  base,
  postType,
  entry,
  currentLocale,
  dirty,
  canPublish,
  canUpdate,
  contentActions,
  pendingReleases,
  autosave,
  livePreviewOpen,
  liveDoc,
  liveError,
  liveStatus,
  onToggleLivePreview,
  onRefreshLivePreview,
  onCopyUnsavedChanges,
  reloadHref,
}: {
  base: string
  postType: PostType
  entry?: Entry
  currentLocale: string
  dirty: boolean
  canPublish: boolean
  canUpdate: boolean
  contentActions?: string[]
  pendingReleases?: PendingReleaseSummary[]
  autosave: ReturnType<typeof useDraftAutosave>
  livePreviewOpen: boolean
  liveDoc: RenderedDocument | null
  liveError: string
  liveStatus: "idle" | "loading" | "ready"
  onToggleLivePreview: () => void
  onRefreshLivePreview: () => void
  onCopyUnsavedChanges: () => void
  reloadHref: string
}) {
  return (
    <>
      {entry && (
        <>
          {(contentActions === undefined || (canPublish && canUpdate)) && (
            <PublishBar
              base={base}
              currentLocale={currentLocale}
              dirty={dirty}
              draftId={autosave.draftId}
              entry={entry}
              livePreviewOpen={livePreviewOpen}
              onToggleLivePreview={onToggleLivePreview}
              pendingReleases={pendingReleases}
              postType={postType}
            />
          )}
          {contentActions !== undefined && !(canPublish && canUpdate) && (
            <RestrictedPublication
              base={base}
              postType={postType}
              entry={entry}
              draftId={autosave.draftId}
              currentLocale={currentLocale}
              dirty={dirty}
              canPublish={canPublish}
              canUpdate={canUpdate}
              pendingReleases={pendingReleases}
              livePreviewOpen={livePreviewOpen}
              onToggleLivePreview={onToggleLivePreview}
            />
          )}
          <TranslationAction
            base={base}
            postType={postType}
            entry={entry}
            locale={currentLocale}
            draftId={autosave.draftId}
            disabled={dirty || autosave.status === "saving"}
          />
        </>
      )}
      {entry && livePreviewOpen && (
        <LivePreviewPane
          doc={liveDoc}
          error={liveError}
          loading={liveStatus === "loading"}
          onRefresh={onRefreshLivePreview}
        />
      )}
      {entry && autosave.status !== "idle" && (
        <AutosaveNotice
          note={autosave.note}
          onCopy={onCopyUnsavedChanges}
          reloadHref={reloadHref}
          status={autosave.status}
        />
      )}
    </>
  )
}

function restrictedPublicationControls({
  base,
  entry,
  draftId,
  currentLocale,
  canPublish,
  canUpdate,
  pendingReleases,
  menuPublishContent,
  menuManageCMS,
}: {
  base: string
  entry: Entry
  draftId: string
  currentLocale: string
  canPublish: boolean
  canUpdate: boolean
  pendingReleases?: PendingReleaseSummary[]
  menuPublishContent?: boolean
  menuManageCMS: boolean
}) {
  const allowedToPublish = canPublish && (menuPublishContent ?? menuManageCMS)
  const active = entry.status !== "in_trash"
  const state = entry.publicationState ?? "draft"

  const localeQuery = currentLocale
    ? `?locale=${encodeURIComponent(currentLocale)}`
    : ""

  return {
    badgeLabel:
      state === "published"
        ? "Published"
        : state === "modified"
          ? "Modified draft"
          : "Private draft",
    badgeVariant:
      state === "published" ? ("default" as const) : ("secondary" as const),
    previewHref: `${base}/${entry.id}/preview${localeQuery}${localeQuery ? "&" : "?"}revision=${encodeURIComponent(draftId)}`,
    editHref: `${base}/${entry.id}/edit${localeQuery}`,
    showRelease:
      canPublish &&
      Boolean(pendingReleases?.length) &&
      entry.status === "draft",
    showPublish:
      allowedToPublish && active && Boolean(draftId) && state !== "published",
    showDiscard: canUpdate && active && state === "modified",
    showUnpublish: allowedToPublish && active && Boolean(entry.publishedId),
  }
}

export function RestrictedPublication({
  base,
  postType,
  entry,
  draftId,
  currentLocale,
  dirty,
  canPublish,
  canUpdate,
  pendingReleases,
  livePreviewOpen,
  onToggleLivePreview,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
  currentLocale: string
  dirty: boolean
  canPublish: boolean
  canUpdate: boolean
  pendingReleases?: PendingReleaseSummary[]
  livePreviewOpen?: boolean
  onToggleLivePreview?: () => void
}) {
  const {
    props: { menuPublishContent, menuManageCMS },
  } = usePage<{ menuPublishContent?: boolean; menuManageCMS: boolean }>()

  const controls = restrictedPublicationControls({
    base,
    entry,
    draftId,
    currentLocale,
    canPublish,
    canUpdate,
    pendingReleases,
    menuPublishContent,
    menuManageCMS,
  })

  return (
    <Box
      render={
        <section
          aria-label="Publication status"
          {...stylex.props(styles.actions)}
        />
      }
    >
      <Badge variant={controls.badgeVariant}>{controls.badgeLabel}</Badge>
      <Button
        size="sm"
        variant="outline"
        render={<Link href={controls.previewHref} />}
      >
        Preview draft
      </Button>
      {onToggleLivePreview && (
        <Button
          type="button"
          size="sm"
          variant={livePreviewOpen ? "secondary" : "outline"}
          onClick={onToggleLivePreview}
        >
          {livePreviewOpen ? "Hide live preview" : "Live preview"}
        </Button>
      )}
      {controls.showRelease && pendingReleases && (
        <AddToReleaseForm
          postType={postType}
          entry={entry}
          draftId={draftId}
          currentLocale={currentLocale}
          releases={pendingReleases}
          returnTo={controls.editHref}
          disabled={dirty}
        />
      )}
      {controls.showPublish && (
        <PublishActionForm
          action={`${base}/${entry.id}/publish`}
          schemaRevision={postType.activeId}
          expectedDraft={draftId}
          expectedPublished={entry.publishedId ?? ""}
          locale={currentLocale}
          label="Publish"
          disabled={dirty}
        />
      )}
      {controls.showDiscard && (
        <PublishActionForm
          action={`${base}/${entry.id}/discard`}
          schemaRevision={postType.activeId}
          expectedDraft={draftId}
          locale={currentLocale}
          label="Discard draft changes"
          variant="outline"
          disabled={dirty}
        />
      )}
      {controls.showUnpublish && entry.publishedId && (
        <PublishActionForm
          action={`${base}/${entry.id}/unpublish`}
          schemaRevision={postType.activeId}
          expectedDraft={draftId}
          expectedPublished={entry.publishedId}
          locale={currentLocale}
          mode="keep_draft"
          label="Unpublish"
          variant="outline"
          disabled={dirty}
        />
      )}
    </Box>
  )
}

export function TrashedTranslation({
  postType,
  entry,
  currentLocale,
}: {
  postType: PostType
  entry: Entry
  currentLocale: string
}) {
  const base = `/dashboard/content/${postType.id}`

  return (
    <Workspace
      narrow
      title={`Edit ${postType.label}`}
      actions={
        <EntryHeader
          base={base}
          postType={postType}
          entry={entry}
          currentLocale={currentLocale}
        />
      }
    >
      <Stack>
        <Heading render={<h2>Translation in trash</h2>} />
        <Text>This translation is not publicly available.</Text>
        <TranslationAction
          base={base}
          postType={postType}
          entry={entry}
          locale={currentLocale}
          draftId={entry.trashedDraftId ?? ""}
          restore
          disabled={entry.status !== "draft"}
        />
        <Button
          variant="outline"
          render={
            <Link href={entryEditHref(base, entry, postType.defaultLocale)} />
          }
        >
          Back to default translation
        </Button>
      </Stack>
    </Workspace>
  )
}

export function TranslationAction({
  base,
  postType,
  entry,
  locale,
  draftId,
  restore = false,
  disabled,
}: {
  base: string
  postType: PostType
  entry: Entry
  locale: string
  draftId: string
  restore?: boolean
  disabled: boolean
}) {
  const {
    props: { menuManageContent, menuPublishContent, contentActions },
  } = usePage<{
    menuManageContent: boolean
    menuPublishContent: boolean
    contentActions?: string[]
  }>()

  const confirmTrash = useEventCallback(
    () =>
      restore ||
      window.confirm(
        "Move this translation to trash? It will be removed from public access with no fallback to the default language.",
      ),
  )

  if (!menuManageContent || !draftId || !locale) return null

  if (contentActions && !contentActions.includes(restore ? "update" : "delete"))
    return null

  if (!restore && contentActions && !contentActions.includes("publish"))
    return null

  if (
    !restore &&
    (!menuPublishContent ||
      locale === postType.defaultLocale ||
      entry.status !== "draft")
  )
    return null

  return (
    <Form
      action={`${base}/${entry.id}/${restore ? "restore-translation" : "trash-translation"}`}
      method="post"
      onBefore={confirmTrash}
    >
      {({ errors, processing }) => (
        <Stack>
          <FormErrors errors={errors} />
          <input type="hidden" name="locale" value={locale} />
          <input
            type="hidden"
            name="schemaRevision"
            value={postType.activeId}
          />
          <input type="hidden" name="expectedDraft" value={draftId} />
          <input
            type="hidden"
            name="expectedPublished"
            value={restore ? "" : (entry.publishedId ?? "")}
          />
          <Button
            type="submit"
            variant="outline"
            disabled={disabled || processing}
          >
            {restore ? "Restore translation" : "Move translation to trash"}
          </Button>
        </Stack>
      )}
    </Form>
  )
}

export function LivePreviewPane({
  doc,
  loading,
  error,
  onRefresh,
}: {
  doc: RenderedDocument | null
  loading: boolean
  error: string
  onRefresh: () => void
}) {
  return (
    <Box
      render={
        <section
          aria-label="Live preview"
          {...stylex.props(styles.inversePanel)}
        />
      }
    >
      <Stack>
        <Box render={<div {...stylex.props(styles.actions)} />}>
          <Heading render={<h2>Live draft preview</h2>} />
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={loading}
            onClick={onRefresh}
          >
            {loading ? "Refreshing..." : "Refresh preview"}
          </Button>
        </Box>
        {error && (
          <Text size="small" tone="destructive" role="alert">
            {error}
          </Text>
        )}
        {doc && <RenderedDocumentView doc={doc} />}
      </Stack>
    </Box>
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
  editorialReview,
  editorialComments,
  editorialWorkflow,
  editorialStages,
  assignableStaff,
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
  editorialReview?: EditorialReview
  editorialComments?: EditorialComment[]
  editorialWorkflow?: ReviewWorkflow | null
  editorialStages?: ReviewStage[]
  assignableStaff?: StaffAssignee[]
}) {
  const {
    props: { contentActions },
  } = usePage<{ contentActions?: string[] }>()

  return (
    <>
      <EntryActionsBar
        base={base}
        postType={postType}
        entry={entry}
        draftId={draftId}
        dirty={dirty}
      />
      <Box render={<div {...stylex.props(styles.reviewGrid)} />}>
        {editorialReview && (
          <EditorialWorkflowPanel
            assignableStaff={assignableStaff}
            base={base}
            comments={editorialComments ?? emptyComments}
            currentLocale={currentLocale}
            entryId={entry.id}
            review={editorialReview}
            stages={editorialStages}
            workflow={editorialWorkflow}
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
        {(contentActions?.includes("update") ?? true) &&
          revisions &&
          revisions.length > 0 && (
            <RevisionsPanel
              base={base}
              dirty={dirty}
              draftId={draftId}
              entry={entry}
              postType={postType}
              revisions={revisions}
            />
          )}
        {postType.locales && postType.locales.length > 1 && (
          <TranslationJobsPanel
            base={base}
            defaultLocale={postType.defaultLocale ?? postType.locales[0] ?? ""}
            entryId={entry.id}
            locales={postType.locales}
          />
        )}
      </Box>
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
    <Box render={<div {...stylex.props(styles.actions)} />}>
      <Button
        size="sm"
        variant="ghost"
        render={<Link href={isSingleton ? "/dashboard/post-types" : base} />}
      >
        <ArrowLeftIcon size={16} aria-hidden />
        {isSingleton ? "Post types" : postType.plural}
      </Button>
      {entry && postType.locales && postType.locales.length > 0 && (
        <LocaleSwitcher
          base={base}
          postType={postType}
          entry={entry}
          currentLocale={currentLocale}
        />
      )}
    </Box>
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
  const {
    props: { contentActions },
  } = usePage<{ contentActions?: string[] }>()

  const isSingleton = postType.kind === "singleton"
  const isTrashed = entry.status === "in_trash"

  const canDuplicate = contentActions?.includes("create") ?? true
  const canTrash = contentActions?.includes("delete") ?? true

  return (
    <Box render={<div {...stylex.props(styles.actions)} />}>
      {canDuplicate && !isSingleton && entry.status === "draft" && (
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
      {canTrash && (
        <EntryAction
          base={base}
          postType={postType}
          entry={entry}
          draftId={draftId}
          action={isTrashed ? "restore" : "trash"}
          label={isTrashed ? "Restore" : "Move to trash"}
          disabled={dirty}
        />
      )}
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
  const trashed = new Set(entry.trashedLocales ?? [])

  return (
    <Box
      render={
        <nav aria-label="Content locales" {...stylex.props(styles.actions)} />
      }
    >
      {(postType.locales ?? []).map((code) => {
        const isDefault = code === postType.defaultLocale
        const hasDraft = available.has(code)

        const isTrashed = trashed.has(code)

        const suffix = isDefault
          ? " (default)"
          : isTrashed
            ? " (in trash)"
            : hasDraft
              ? ""
              : " (new)"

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

function slugSource(
  field: Field,
  byKey: Map<string, Field>,
  values: Record<string, FieldValue>,
) {
  if (field.kind !== "slug" || !field.constraints?.sourceKey) return undefined

  const source = byKey.get(field.constraints.sourceKey)
  const value = source ? values[source.id] : undefined

  return value != null && !(value instanceof Object) ? `${value}` : undefined
}

const detailKinds = new Set(["date", "datetime", "media"])

function entrySection(field: Field) {
  if (field.tab === "SEO") return "SEO"

  if (field.kind === "relation") return "Related entries"

  return detailKinds.has(field.kind) ? "Entry details" : "Content"
}

export function EntryFieldsList({
  readOnlyFieldIds,
  readOnly = false,
  availableLocales,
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
  readOnlyFieldIds: string[]
  readOnly?: boolean
  availableLocales?: string[]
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
  const lockedIds = new Set(readOnlyFieldIds)

  const otherDrafts = availableLocales
    ?.filter((code) => code !== defaultLocale)
    .join(", ")

  const byKey = new Map(fields.map((item) => [item.key, item]))

  const sections: Record<ReturnType<typeof entrySection>, ReactNode[]> = {
    Content: [],
    "Entry details": [],
    "Related entries": [],
    SEO: [],
  }

  for (const field of fields) {
    if (!isFieldVisible(field, fields, values)) continue

    if (tabs.length > 0 && tabName(field) !== currentTab) continue

    const lockedShared = isNonDefaultLocale && !field.localized
    const fieldReadOnly = readOnly || lockedIds.has(field.id)

    sections[entrySection(field)].push(
      <EntryField
        key={`${field.id}-${fieldReadOnly}`}
        readOnly={fieldReadOnly}
        field={field}
        value={values[field.id]}
        error={errors[field.key]}
        allErrors={errors}
        relationOptions={relationOptions}
        mediaAssets={mediaAssets}
        sourceValue={slugSource(field, byKey, values)}
        otherDrafts={otherDrafts}
        lockedShared={lockedShared}
        defaultLocale={defaultLocale}
        onChange={onChange}
      />,
    )
  }

  const visible = Object.entries(sections).filter(
    ([, items]) => items.length > 0,
  )

  if (!visible.length)
    return <Text tone="muted">No fields are visible in this section.</Text>

  return (
    <Box render={<div {...stylex.props(styles.columns)} />}>
      {visible.map(([title, items], index) => (
        <Box
          key={title}
          render={
            <section
              {...stylex.props(styles.fields, index > 0 && styles.divider)}
            />
          }
        >
          <Heading
            render={<h2 {...stylex.props(styles.sectionTitle)}>{title}</h2>}
          />
          {items}
        </Box>
      ))}
    </Box>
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
        <fieldset
          aria-label="Form sections"
          {...stylex.props(styles.actions, styles.tabs)}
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
      aria-pressed={active}
      size="sm"
      variant={active ? "secondary" : "ghost"}
      onClick={handleSelect}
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
  otherDrafts,
  lockedShared,
  readOnly,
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
  otherDrafts?: string
  readOnly: boolean
  lockedShared: boolean
  defaultLocale?: string
  onChange: (id: string, value: FieldValue) => void
}) {
  const locked = lockedShared || readOnly

  const change = useEventCallback((value: FieldValue) => {
    if (!locked) onChange(field.id, value)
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
        preview={locked}
        onChange={change}
      />
      {!field.localized && !locked && otherDrafts && (
        <Text tone="muted" size="small">
          Edits also affect drafts in {otherDrafts}. Published versions stay
          unchanged.
          {field.kind === "relation" &&
            " If a translation is missing, its draft keeps the previous link."}
        </Text>
      )}
      {readOnly && (
        <Text tone="muted" size="small">
          Read only
        </Text>
      )}
      {lockedShared && !readOnly && (
        <Text tone="muted" size="small">
          Shared field — edit in default locale ({defaultLocale}).
        </Text>
      )}
      {!field.required &&
        field.kind !== "computed" &&
        field.kind !== "password" &&
        field.kind !== "relation" &&
        !locked &&
        value != null && (
          <Button
            onClick={clearField}
            size="sm"
            variant="ghost"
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
    display: "grid",
    gridTemplateColumns: "minmax(0,1fr)",
    gap: "1rem",
    minInlineSize: 0,
  },
  columns: {
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderWidth: 1,
    borderRadius: "clamp(1rem, 2vw, 2rem)",
    minInlineSize: 0,
  },
  fields: {
    display: "flex",
    flexDirection: "column",
    minInlineSize: 0,
    gap: "1.5rem",
    padding: {
      default: "1.125rem",
      "@media (min-width: 768px)": "clamp(2rem, 3vw, 3rem)",
    },
  },
  sectionTitle: {
    fontSize: { ":is(h2)": "1.125rem" },
    fontWeight: 500,
    lineHeight: "1.75rem",
    letterSpacing: "normal",
  },
  divider: {
    borderTopStyle: "solid",
    borderTopWidth: 1,
    borderTopColor: tokens["--border"],
  },
  saveBar: {
    display: "flex",
    justifyContent: "space-between",
    alignItems: "center",
    gap: "0.75rem",
    position: "sticky",
    bottom: "max(0.75rem,env(safe-area-inset-bottom))",
    zIndex: 2,
    backgroundColor: tokens["--background"],
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: "calc(var(--radius) + 0.5rem)",
    padding: "0.75rem 1rem",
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
  tabs: { borderWidth: 0, padding: 0, margin: 0, minInlineSize: 0 },
  reviewGrid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit,minmax(min(100%, 27rem), 1fr))",
    gap: "1.25rem",
    alignItems: "start",
  },
  inversePanel: {
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 4)`,
    minInlineSize: 0,
  },
})
