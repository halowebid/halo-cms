import { Form, Link, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { PlusIcon, SearchIcon } from "lucide-react"
import { useState } from "react"

import type { Entry, PostType } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Table,
  TableCaption,
  TableHeader,
  TableRow,
  TableHead,
  TableCell,
  TableBody,
} from "@/components/ui/table"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

type BulkEntryAction = "publish" | "unpublish" | "trash" | "restore"

interface BulkSelection {
  action: BulkEntryAction
  ids: string[]
  versions: Record<string, number>
}

const statusFilters = [
  { value: "", label: "All" },
  { value: "draft", label: "Drafts" },
  { value: "in_trash", label: "Trash" },
]

function buildEntriesListURL(
  base: string,
  current: { search: string; status: string },
  next: { search?: string; status?: string; page?: number },
) {
  const params = new URLSearchParams()
  const nextSearch = next.search ?? current.search
  const nextStatus = next.status ?? current.status
  const nextPage = next.page ?? 1

  if (nextSearch) params.set("search", nextSearch)

  if (nextStatus) params.set("status", nextStatus)

  if (nextPage > 1) params.set("page", String(nextPage))

  const query = params.toString()

  return query ? `${base}?${query}` : base
}

export function EntriesToolbar({
  base,
  label,
  plural,
  search,
  status,
  canCreate = true,
}: {
  base: string
  canCreate?: boolean
  label: string
  plural: string
  search: string
  status: string
}) {
  return (
    <Box render={<div {...stylex.props(styles.toolbar)} />}>
      <Form action={base} method="get" {...stylex.props(styles.searchForm)}>
        {({ processing }) => (
          <Box render={<div {...stylex.props(styles.search)} />}>
            {status && <input type="hidden" name="status" value={status} />}
            <Input
              key={search}
              type="search"
              name="search"
              aria-label={`Search ${plural}`}
              placeholder={`Search ${plural}`}
              defaultValue={search}
            />
            <Button variant="outline" type="submit" disabled={processing}>
              <SearchIcon size={16} aria-hidden />
              Search
            </Button>
            {search && (
              <Button
                variant="ghost"
                render={
                  <Link
                    href={buildEntriesListURL(
                      base,
                      { search, status },
                      { search: "" },
                    )}
                  />
                }
              >
                Clear
              </Button>
            )}
          </Box>
        )}
      </Form>
      <Box
        render={
          <nav aria-label="Status filter" {...stylex.props(styles.actions)} />
        }
      >
        {statusFilters.map((item) => (
          <Button
            key={item.value || "all"}
            size="sm"
            variant={status === item.value ? "secondary" : "ghost"}
            render={
              <Link
                href={buildEntriesListURL(
                  base,
                  { search, status },
                  { status: item.value, page: 1 },
                )}
                aria-current={status === item.value ? "page" : undefined}
              />
            }
          >
            {item.label}
          </Button>
        ))}
      </Box>
      {canCreate && (
        <Button
          render={<Link href={`${base}/create`} />}
          size="sm"
          xstyle={styles.create}
        >
          <PlusIcon size={16} aria-hidden />
          New {label}
        </Button>
      )}
    </Box>
  )
}

export function EntriesEmptyState({
  base,
  search,
  status,
  canCreate = true,
}: {
  base: string
  canCreate?: boolean
  search: string
  status: string
}) {
  const message = search
    ? "No matches. Try a different search or clear your filters."
    : status === "in_trash"
      ? "Trash is empty."
      : status
        ? "No entries in this status."
        : canCreate
          ? "No entries yet. Create one to get started."
          : "No entries yet."

  return (
    <Box render={<div {...stylex.props(styles.empty)} />}>
      <Text tone="muted">{message}</Text>
      {(search || status) && (
        <Button variant="outline" size="sm" render={<Link href={base} />}>
          Clear filters
        </Button>
      )}
    </Box>
  )
}

interface EntriesIndexProps {
  bulkMatches: Record<string, number> | null
  bulkLimitExceeded: boolean
  contentActions?: string[]
  postType: PostType
  entries: Entry[]
  search: string
  status?: string
  page: number
  hasMore: boolean
}

export function EntriesIndex(props: EntriesIndexProps) {
  return (
    <EntriesIndexContent
      key={JSON.stringify([
        props.postType.id,
        props.search,
        props.status ?? "",
        props.page,
      ])}
      {...props}
    />
  )
}

export function MatchingEntries({
  count,
  selected,
  exceeded,
  onSelect,
}: {
  count: number
  selected: number
  exceeded: boolean
  onSelect: () => void
}) {
  if (exceeded)
    return <Text>More than 100 matches. Narrow the filters to select all.</Text>

  if (count <= selected) return null

  return (
    <Button variant="outline" size="sm" onClick={onSelect}>
      Select all {count} matching entries
    </Button>
  )
}

function entrySelection(
  entries: Entry[],
  bulkMatches: EntriesIndexProps["bulkMatches"],
  selectedIds: string[],
) {
  const pageIds = entries.flatMap((item) =>
    item.version === undefined ? [] : [item.id],
  )

  const matchingIds = Object.keys(bulkMatches ?? {})
  const selectable = new Set(bulkMatches ? matchingIds : pageIds)
  const selectedSet = new Set(selectedIds.filter((id) => selectable.has(id)))

  const allSelected =
    pageIds.length > 0 && pageIds.every((id) => selectedSet.has(id))

  return { pageIds, matchingIds, selectedSet, allSelected }
}

export function EntriesIndexContent({
  postType,
  entries,
  search,
  status = "",
  page,
  hasMore,
  contentActions,
  bulkMatches,
  bulkLimitExceeded,
}: EntriesIndexProps) {
  const canCreate = contentActions?.includes("create") ?? true
  const canPublish = contentActions?.includes("publish") ?? true
  const canDelete = contentActions?.includes("delete") ?? true
  const canSelect = canPublish || canDelete
  const base = `/dashboard/content/${postType.id}`
  const [selectedIds, setSelectedIds] = useState<string[]>([])

  const [pendingSelection, setPendingSelection] =
    useState<BulkSelection | null>(null)

  const { bulkResult } = usePage().flash

  const { pageIds, matchingIds, selectedSet, allSelected } = entrySelection(
    entries,
    bulkMatches,
    selectedIds,
  )

  const selectMatches = useEventCallback(() => {
    setSelectedIds(matchingIds)
    setPendingSelection(null)
  })

  const toggleEntry = useEventCallback((id: string, checked: boolean) => {
    setSelectedIds((prev) =>
      checked
        ? prev.includes(id)
          ? prev
          : [...prev, id]
        : prev.filter((item) => item !== id),
    )
    setPendingSelection(null)
  })

  const toggleAll = useEventCallback((checked: boolean | "indeterminate") => {
    setSelectedIds(checked === true ? pageIds : [])
    setPendingSelection(null)
  })

  const clearSelection = useEventCallback(() => {
    setSelectedIds([])
    setPendingSelection(null)
  })

  const requestAction = useEventCallback((action: BulkEntryAction) => {
    const ids = [...selectedSet]

    const versions = Object.fromEntries(
      entries.map((entry) => [entry.id, Number(entry.version)]),
    )

    setPendingSelection({
      action,
      ids,
      versions: Object.fromEntries(
        ids.map((id) => [id, versions[id] ?? bulkMatches?.[id]]),
      ),
    })
  })

  const requestPublish = useEventCallback(() => requestAction("publish"))
  const requestUnpublish = useEventCallback(() => requestAction("unpublish"))
  const requestTrash = useEventCallback(() => requestAction("trash"))
  const requestRestore = useEventCallback(() => requestAction("restore"))
  const cancelBulk = useEventCallback(() => setPendingSelection(null))

  return (
    <Workspace title={postType.plural}>
      <EntriesToolbar
        base={base}
        canCreate={canCreate}
        label={postType.label}
        plural={postType.plural}
        search={search}
        status={status}
      />
      {isString(bulkResult) && <output>{bulkResult}</output>}
      {entries.length > 0 ? (
        <>
          {canSelect && allSelected && (
            <MatchingEntries
              count={matchingIds.length}
              selected={selectedSet.size}
              exceeded={bulkLimitExceeded}
              onSelect={selectMatches}
            />
          )}
          {canSelect && selectedSet.size > 0 && (
            <BulkEntriesActionBar
              bulkPath={`${base}/bulk`}
              canDelete={canDelete}
              canPublish={canPublish}
              defaultLocale={postType.defaultLocale}
              pendingSelection={pendingSelection}
              selectedCount={selectedSet.size}
              onCancel={cancelBulk}
              onClear={clearSelection}
              onRequestPublish={requestPublish}
              onRequestRestore={requestRestore}
              onRequestTrash={requestTrash}
              onRequestUnpublish={requestUnpublish}
            />
          )}
          <Box render={<div {...stylex.props(styles.desktopList)} />}>
            <Table variant="card" rowBorders>
              <TableCaption>
                {postType.plural} · Page {page}
              </TableCaption>
              <TableHeader>
                <TableRow>
                  {canSelect && (
                    <TableHead scope="col">
                      <Checkbox
                        aria-label="Select all entries on page"
                        checked={allSelected}
                        disabled={pageIds.length === 0}
                        onCheckedChange={toggleAll}
                      />
                    </TableHead>
                  )}
                  <TableHead scope="col">Title</TableHead>
                  <TableHead scope="col">Status</TableHead>
                  <TableHead scope="col">Actions</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {entries.map((entry) => (
                  <EntryRow
                    key={entry.id}
                    entry={entry}
                    base={base}
                    canSelect={canSelect}
                    selected={selectedSet.has(entry.id)}
                    onToggleSelect={toggleEntry}
                  />
                ))}
              </TableBody>
            </Table>
          </Box>
          <Box
            render={
              <ul
                aria-label={`${postType.plural} · Page ${page}`}
                {...stylex.props(styles.mobileList)}
              />
            }
          >
            {entries.map((entry) => (
              <MobileEntryItem
                key={entry.id}
                entry={entry}
                base={base}
                canSelect={canSelect}
                selected={selectedSet.has(entry.id)}
                onToggleSelect={toggleEntry}
              />
            ))}
          </Box>
        </>
      ) : (
        <EntriesEmptyState
          base={base}
          canCreate={canCreate}
          search={search}
          status={status}
        />
      )}
      <Box render={<div {...stylex.props(styles.actions)} />}>
        {page > 1 && (
          <Button
            render={
              <Link
                href={buildEntriesListURL(
                  base,
                  { search, status },
                  { page: page - 1 },
                )}
              />
            }
            variant="outline"
          >
            Previous
          </Button>
        )}

        {hasMore && (
          <Button
            render={
              <Link
                href={buildEntriesListURL(
                  base,
                  { search, status },
                  { page: page + 1 },
                )}
              />
            }
            variant="outline"
          >
            Next
          </Button>
        )}
      </Box>
      <Box>
        <Button
          variant="ghost"
          size="sm"
          render={<Link href="/dashboard/post-types" />}
        >
          Post types
        </Button>
      </Box>
    </Workspace>
  )
}

function entryStatus(entry: Entry) {
  if (entry.status === "in_trash") return "Trash"

  if (entry.publicationState === "published") return "Published"

  if (entry.publicationState === "modified") return "Modified"

  return "Draft"
}

const bulkActionLabels: Record<BulkEntryAction, string> = {
  publish: "Publish",
  unpublish: "Unpublish",
  trash: "Move to trash",
  restore: "Restore",
}

export function BulkEntriesActionBar({
  bulkPath,
  canDelete = true,
  canPublish = true,
  defaultLocale,
  selectedCount,
  pendingSelection,
  onRequestPublish,
  onRequestUnpublish,
  onRequestTrash,
  onRequestRestore,
  onCancel,
  onClear,
}: {
  bulkPath: string
  canDelete?: boolean
  canPublish?: boolean
  defaultLocale?: string
  selectedCount: number
  pendingSelection: BulkSelection | null
  onRequestPublish: () => void
  onRequestUnpublish: () => void
  onRequestTrash: () => void
  onRequestRestore: () => void
  onCancel: () => void
  onClear: () => void
}) {
  return (
    <Box
      render={
        <section
          aria-label="Bulk entry actions"
          {...stylex.props(styles.bulkBar)}
        />
      }
    >
      <HStack>
        <Text>{selectedCount} selected</Text>
        {canPublish && (
          <>
            <Button size="sm" variant="outline" onClick={onRequestPublish}>
              Publish
            </Button>
            <Button size="sm" variant="outline" onClick={onRequestUnpublish}>
              Unpublish
            </Button>
          </>
        )}
        {canDelete && (
          <>
            <Button size="sm" variant="outline" onClick={onRequestRestore}>
              Restore
            </Button>
            <Button size="sm" variant="destructive" onClick={onRequestTrash}>
              Trash
            </Button>
          </>
        )}
        <Button size="sm" variant="ghost" onClick={onClear}>
          Clear
        </Button>
      </HStack>
      {pendingSelection !== null &&
        (pendingSelection.action === "publish" ||
        pendingSelection.action === "unpublish"
          ? canPublish
          : canDelete) && (
          <Form action={bulkPath} method="post" onSuccess={onClear}>
            {({ errors, processing }) => (
              <HStack>
                <input
                  type="hidden"
                  name="action"
                  value={pendingSelection.action}
                />
                <input
                  type="hidden"
                  name="locale"
                  value={defaultLocale ?? ""}
                />
                <input
                  type="hidden"
                  name="documentIdsCsv"
                  value={pendingSelection.ids.join(",")}
                />
                <input
                  type="hidden"
                  name="expectedVersionsJson"
                  value={JSON.stringify(pendingSelection.versions)}
                />
                <Text>
                  Confirm {bulkActionLabels[pendingSelection.action]} for{" "}
                  {pendingSelection.ids.length}{" "}
                  {pendingSelection.ids.length === 1 ? "entry" : "entries"}?
                </Text>
                <Button
                  size="sm"
                  type="submit"
                  variant={
                    pendingSelection.action === "trash"
                      ? "destructive"
                      : "default"
                  }
                  disabled={processing}
                >
                  {processing
                    ? "Applying..."
                    : `Confirm ${bulkActionLabels[pendingSelection.action]}`}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  type="button"
                  onClick={onCancel}
                >
                  Cancel
                </Button>
                {errors.form && (
                  <Text role="alert" tone="destructive">
                    {errors.form}
                  </Text>
                )}
              </HStack>
            )}
          </Form>
        )}
    </Box>
  )
}

export function MobileEntryItem({
  entry,
  base,
  canSelect = true,
  selected,
  onToggleSelect,
}: {
  entry: Entry
  base: string
  canSelect?: boolean
  selected: boolean
  onToggleSelect: (id: string, checked: boolean) => void
}) {
  const title = entry.title || "Untitled"

  const handleChecked = useEventCallback(
    (checked: boolean | "indeterminate") => {
      onToggleSelect(entry.id, checked === true)
    },
  )

  return (
    <Box render={<li {...stylex.props(styles.mobileEntry)} />}>
      <HStack>
        {canSelect && (
          <Label htmlFor={`mobile-entry-${entry.id}`}>
            <Checkbox
              id={`mobile-entry-${entry.id}`}
              aria-label={`Select ${title}`}
              checked={selected}
              disabled={entry.version === undefined}
              onCheckedChange={handleChecked}
            />
          </Label>
        )}
        <Link href={`${base}/${entry.id}/edit`} {...stylex.props(styles.title)}>
          {title}
        </Link>
      </HStack>
      <Box render={<div {...stylex.props(styles.mobileDetails)} />}>
        <Badge variant="secondary">{entryStatus(entry)}</Badge>
        <Button
          variant="ghost"
          size="sm"
          render={
            <Link
              href={`${base}/${entry.id}/edit`}
              aria-label={`Edit ${title}`}
            />
          }
        >
          Edit
        </Button>
      </Box>
    </Box>
  )
}

export function EntryRow({
  entry,
  base,
  canSelect = true,
  selected,
  onToggleSelect,
}: {
  entry: Entry
  base: string
  canSelect?: boolean
  selected: boolean
  onToggleSelect: (id: string, checked: boolean) => void
}) {
  const title = entry.title || "Untitled"
  const href = `${base}/${entry.id}/edit`

  const handleChecked = useEventCallback(
    (checked: boolean | "indeterminate") => {
      onToggleSelect(entry.id, checked === true)
    },
  )

  return (
    <TableRow>
      {canSelect && (
        <TableCell>
          <Checkbox
            aria-label={`Select ${title}`}
            checked={selected}
            disabled={entry.version === undefined}
            onCheckedChange={handleChecked}
          />
        </TableCell>
      )}
      <TableCell>
        <Link href={href} {...stylex.props(styles.title)}>
          {title}
        </Link>
      </TableCell>
      <TableCell>
        <Badge variant="secondary">{entryStatus(entry)}</Badge>
      </TableCell>
      <TableCell>
        <Button
          variant="ghost"
          size="sm"
          render={<Link href={href} aria-label={`Edit ${title}`} />}
        >
          Edit
        </Button>
      </TableCell>
    </TableRow>
  )
}

const styles = stylex.create({
  toolbar: {
    display: "flex",
    alignItems: "center",
    gap: "0.5rem",
    flexWrap: "wrap",
  },
  bulkBar: {
    display: "grid",
    gap: "0.5rem",
    padding: "0.75rem 1rem",
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    backgroundColor: tokens["--card"],
  },
  actions: {
    display: "flex",
    flexWrap: "wrap",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  searchForm: {
    minInlineSize: 0,
    flex: "0 1 25rem",
  },
  search: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: "0.5rem",
    minInlineSize: 0,
  },
  create: {
    marginInlineStart: "auto",
  },
  desktopList: {
    display: { default: "block", "@media (max-width: 600px)": "none" },
  },
  mobileList: {
    display: { default: "none", "@media (max-width: 600px)": "block" },
    listStyle: "none",
    padding: 0,
    margin: 0,
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    backgroundColor: tokens["--card"],
  },
  mobileEntry: {
    padding: "1rem",
    borderBlockEnd: {
      default: `1px solid ${tokens["--border"]}`,
      ":last-child": 0,
    },
    overflowWrap: "anywhere",
  },
  mobileDetails: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: "1rem",
    marginBlockStart: "0.5rem",
  },
  empty: {
    display: "flex",
    flexDirection: "column",
    alignItems: "center",
    gap: "1rem",
    padding: "3rem 1rem",
    textAlign: "center",
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    borderRadius: tokens["--radius"],
    backgroundColor: tokens["--card"],
  },
  title: {
    color: tokens["--foreground"],
    display: "inline-block",
    maxInlineSize: "100%",
    whiteSpace: "normal",
    overflowWrap: "anywhere",
    lineHeight: 1.5,
    fontWeight: 500,
    textDecoration: { default: "none", ":hover": "underline" },
  },
})

export { EntriesIndex as default }
