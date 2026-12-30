import { Form, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { Entry, PendingReleaseSummary, PostType } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

export function PublishActionForm({
  action,
  schemaRevision,
  expectedDraft,
  expectedPublished,
  locale,
  mode,
  label,
  variant = "default",
  disabled,
}: {
  action: string
  schemaRevision: string
  expectedDraft: string
  expectedPublished?: string
  locale: string
  mode?: string
  label: string
  variant?: "default" | "outline"
  disabled: boolean
}) {
  return (
    <Form action={action} method="post">
      {({ processing }) => (
        <>
          <input type="hidden" name="schemaRevision" value={schemaRevision} />
          <input type="hidden" name="expectedDraft" value={expectedDraft} />
          {expectedPublished !== undefined && (
            <input
              type="hidden"
              name="expectedPublished"
              value={expectedPublished}
            />
          )}
          <input type="hidden" name="locale" value={locale} />
          {mode && <input type="hidden" name="mode" value={mode} />}
          <Button
            type="submit"
            size="sm"
            variant={variant}
            disabled={processing || disabled}
          >
            {label}
          </Button>
        </>
      )}
    </Form>
  )
}

export function AddToReleaseForm({
  postType,
  entry,
  draftId,
  currentLocale,
  releases,
  returnTo,
  disabled,
}: {
  postType: PostType
  entry: Entry
  draftId: string
  currentLocale: string
  releases: PendingReleaseSummary[]
  returnTo: string
  disabled: boolean
}) {
  const [releaseId, setReleaseId] = useState(() => releases[0]?.id ?? "")

  const handleReleaseChange = useEventCallback((value: string | null) => {
    setReleaseId(value ?? "")
  })

  const selectedRelease = releases.find((rel) => rel.id === releaseId)

  if (!releaseId) return null

  return (
    <Form action={`/dashboard/releases/${releaseId}/items`} method="post">
      {({ processing }) => (
        <Box render={<div {...stylex.props(styles.row)} />}>
          <input type="hidden" name="typeId" value={postType.id} />
          <input type="hidden" name="documentId" value={entry.id} />
          <input type="hidden" name="locale" value={currentLocale} />
          <input type="hidden" name="action" value="publish" />
          <input
            type="hidden"
            name="schemaRevision"
            value={postType.activeId}
          />
          <input type="hidden" name="expectedDraft" value={draftId} />
          <input
            type="hidden"
            name="expectedPublished"
            value={entry.publishedId ?? ""}
          />
          <input type="hidden" name="returnTo" value={returnTo} />
          <Select value={releaseId} onValueChange={handleReleaseChange}>
            <SelectTrigger aria-label="Target release" size="sm">
              <SelectValue>{selectedRelease?.name ?? releaseId}</SelectValue>
            </SelectTrigger>
            <SelectPopup>
              {releases.map((rel) => (
                <SelectItem key={rel.id} value={rel.id}>
                  {rel.name}
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
          <Button
            type="submit"
            size="sm"
            variant="outline"
            disabled={processing || disabled}
          >
            Add to release
          </Button>
        </Box>
      )}
    </Form>
  )
}

function resolvePublishControls({
  base,
  postType,
  entry,
  draftId,
  currentLocale,
  canPublish,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
  currentLocale: string
  canPublish: boolean
}) {
  const state = entry.publicationState ?? "draft"
  const isPublished = Boolean(entry.publishedId)
  const isActive = entry.status !== "in_trash"

  const localeQuery = currentLocale
    ? `?locale=${encodeURIComponent(currentLocale)}`
    : ""

  const badgeLabel =
    state === "published"
      ? "Published"
      : state === "modified"
        ? "Modified draft"
        : "Private draft"

  const badgeVariant: "default" | "secondary" =
    state === "published" ? "default" : "secondary"

  return {
    badgeLabel,
    badgeVariant,
    previewHref: `${base}/${entry.id}/preview${localeQuery}${localeQuery ? "&" : "?"}revision=${encodeURIComponent(draftId)}`,
    editHref: `${base}/${entry.id}/edit${localeQuery}`,
    liveHref: isPublished
      ? `/content/${postType.key}/${entry.id}${localeQuery}`
      : "",
    showPublish:
      canPublish && isActive && Boolean(draftId) && state !== "published",
    showDiscard: isActive && state === "modified",
    showUnpublish: canPublish && isActive && isPublished,
  }
}

export function PublishBar({
  base,
  postType,
  entry,
  draftId,
  currentLocale,
  dirty,
  livePreviewOpen,
  onToggleLivePreview,
  pendingReleases,
}: {
  base: string
  postType: PostType
  entry: Entry
  draftId: string
  currentLocale: string
  dirty: boolean
  livePreviewOpen?: boolean
  onToggleLivePreview?: () => void
  pendingReleases?: PendingReleaseSummary[]
}) {
  const {
    props: { menuPublishContent, menuManageCMS },
  } = usePage<{ menuPublishContent?: boolean; menuManageCMS: boolean }>()

  const controls = resolvePublishControls({
    base,
    postType,
    entry,
    draftId,
    currentLocale,
    canPublish: menuPublishContent ?? menuManageCMS,
  })

  return (
    <Box
      render={
        <section
          aria-label="Publication status"
          {...stylex.props(styles.bar)}
        />
      }
    >
      <Box render={<div {...stylex.props(styles.row)} />}>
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
        {controls.liveHref && (
          <Button
            size="sm"
            variant="ghost"
            render={<Link href={controls.liveHref} />}
          >
            View live
          </Button>
        )}
      </Box>
      <Box render={<div {...stylex.props(styles.row)} />}>
        {pendingReleases &&
          pendingReleases.length > 0 &&
          entry.status === "draft" && (
            <AddToReleaseForm
              currentLocale={currentLocale}
              disabled={dirty}
              draftId={draftId}
              entry={entry}
              postType={postType}
              releases={pendingReleases}
              returnTo={controls.editHref}
            />
          )}
        {controls.showPublish && (
          <PublishActionForm
            action={`${base}/${entry.id}/publish`}
            expectedPublished={entry.publishedId ?? ""}
            schemaRevision={postType.activeId}
            expectedDraft={draftId}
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
        {controls.showUnpublish && (
          <PublishActionForm
            action={`${base}/${entry.id}/unpublish`}
            expectedPublished={entry.publishedId ?? ""}
            schemaRevision={postType.activeId}
            expectedDraft={draftId}
            locale={currentLocale}
            mode="keep_draft"
            label="Unpublish"
            variant="outline"
            disabled={dirty}
          />
        )}
        {dirty && (
          <Text size="small" tone="muted">
            Save draft before publishing.
          </Text>
        )}
      </Box>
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
  bar: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    backgroundColor: tokens["--background"],
    borderColor: tokens["--border"],
    borderRadius: "calc(var(--radius) + 0.5rem)",
    borderStyle: "solid",
    borderWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 2.5)`,
    paddingInline: "1rem",
    minInlineSize: 0,
    overflowWrap: "anywhere",
  },
})
