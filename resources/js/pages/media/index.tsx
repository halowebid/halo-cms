import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { FileIcon, FolderIcon, ImagesIcon, UploadIcon } from "lucide-react"
import { useState } from "react"

import type { MediaAsset, MediaFolder } from "@/types/content"

import { MediaAIBackfillPanel } from "@/components/media-ai-backfill"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogPanel,
  DialogPopup,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
} from "@/components/ui/empty"
import { FileUpload } from "@/components/ui/file-upload"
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
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`

  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`

  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

export function MediaLibrary({
  folders,
  assets,
  currentFolder,
  search,
  kind,
}: {
  folders: MediaFolder[]
  assets: MediaAsset[]
  currentFolder: string
  search: string
  kind: string
}) {
  const filtered = search !== "" || kind !== ""
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const [confirmBulkDelete, setConfirmBulkDelete] = useState(false)

  const assetIds = assets.map((item) => item.id)
  const assetSet = new Set(assetIds)
  const selectedSet = new Set(selectedIds.filter((id) => assetSet.has(id)))
  const selectedCsv = [...selectedSet].join(",")

  const allSelected =
    assetIds.length > 0 && selectedSet.size === assetIds.length

  const toggleAsset = useEventCallback((id: string, checked: boolean) => {
    setSelectedIds((prev) =>
      checked
        ? prev.includes(id)
          ? prev
          : [...prev, id]
        : prev.filter((item) => item !== id),
    )
    setConfirmBulkDelete(false)
  })

  const toggleAllAssets = useEventCallback(
    (checked: boolean | "indeterminate") => {
      setSelectedIds(checked === true ? assetIds : [])
      setConfirmBulkDelete(false)
    },
  )

  const clearSelection = useEventCallback(() => {
    setSelectedIds([])
    setConfirmBulkDelete(false)
  })

  const requestBulkDelete = useEventCallback(() => setConfirmBulkDelete(true))
  const cancelBulkDelete = useEventCallback(() => setConfirmBulkDelete(false))

  const clearFiltersURL = currentFolder
    ? `/dashboard/media?folder=${encodeURIComponent(currentFolder)}`
    : "/dashboard/media"

  return (
    <Workspace
      title="Media library"
      actions={
        <Box render={<div {...stylex.props(styles.headerActions)} />}>
          <MediaFoldersDialog folders={folders} />
          <MediaUploadDialog currentFolder={currentFolder} folders={folders} />
        </Box>
      }
    >
      <Stack>
        <MediaAIBackfillPanel />
        <MediaFilterBar
          currentFolder={currentFolder}
          folders={folders}
          kind={kind}
          search={search}
        />
        {assets.length > 0 ? (
          <Box render={<div {...stylex.props(styles.compactStack)} />}>
            <HStack>
              <Text size="small" tone="muted">
                <output>
                  {assets.length} {assets.length === 1 ? "asset" : "assets"}
                </output>
              </Text>
              <Label htmlFor="select-all-media">
                <Checkbox
                  id="select-all-media"
                  checked={allSelected}
                  onCheckedChange={toggleAllAssets}
                />
                Select all
              </Label>
            </HStack>
            {selectedSet.size > 0 && (
              <BulkMediaActionBar
                confirming={confirmBulkDelete}
                selectedCount={selectedSet.size}
                selectedCsv={selectedCsv}
                onCancel={cancelBulkDelete}
                onClear={clearSelection}
                onRequestDelete={requestBulkDelete}
              />
            )}
            <Box
              render={
                <section aria-label="Assets" {...stylex.props(styles.grid)} />
              }
            >
              {assets.map((asset) => (
                <MediaAssetSelectableCard
                  key={asset.id}
                  asset={asset}
                  folders={folders}
                  selected={selectedSet.has(asset.id)}
                  onToggleSelect={toggleAsset}
                />
              ))}
            </Box>
          </Box>
        ) : (
          <Box render={<div {...stylex.props(styles.libraryEmpty)} />}>
            <Empty>
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <ImagesIcon size={18} aria-hidden />
                </EmptyMedia>
                <Heading
                  render={
                    <h2>{filtered ? "No matching assets" : "No media yet"}</h2>
                  }
                />
                <EmptyDescription>
                  {filtered
                    ? "Try a different name or file type."
                    : "Upload an image or file to use in your entries."}
                </EmptyDescription>
              </EmptyHeader>
              {filtered && (
                <EmptyContent>
                  <Button
                    size="sm"
                    variant="outline"
                    render={<Link href={clearFiltersURL} />}
                  >
                    Clear filters
                  </Button>
                </EmptyContent>
              )}
            </Empty>
          </Box>
        )}
      </Stack>
    </Workspace>
  )
}

const kindLabels = {
  "": "All types",
  image: "Images",
  file: "Documents & files",
}

export function FolderSelect({
  folders,
  value,
  id,
}: {
  folders: MediaFolder[]
  value?: string
  id?: string
}) {
  return (
    <Select key={value} name="folderId" defaultValue={value ?? ""}>
      <SelectTrigger id={id}>
        <SelectValue>
          {(selected) =>
            folders.find((folder) => folder.id === selected)?.name ??
            "Library root"
          }
        </SelectValue>
      </SelectTrigger>
      <SelectPopup>
        <SelectItem value="">Library root</SelectItem>
        {folders.map((folder) => (
          <SelectItem key={folder.id} value={folder.id}>
            {folder.name}
          </SelectItem>
        ))}
      </SelectPopup>
    </Select>
  )
}

export function MediaUploadDialog({
  folders,
  currentFolder,
}: {
  folders: MediaFolder[]
  currentFolder: string
}) {
  const [files, setFiles] = useState<File[]>([])
  const [open, setOpen] = useState(false)

  const closeAfterUpload = useEventCallback(() => {
    setFiles([])
    setOpen(false)
  })

  const addFile = useEventCallback(
    (data: Record<string, string | File | null>) => ({
      ...data,
      file: files[0] ?? null,
    }),
  )

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button />}>
        <UploadIcon size={16} aria-hidden />
        Upload asset
      </DialogTrigger>
      <DialogPopup frameTitle={<DialogTitle>Upload asset</DialogTitle>}>
        <DialogPanel>
          <Form
            action="/dashboard/media/assets"
            encType="multipart/form-data"
            errorBag="uploadMedia"
            method="post"
            resetOnSuccess
            onSuccess={closeAfterUpload}
            transform={addFile}
          >
            {({ errors, processing }) => (
              <Stack>
                {errors.form && (
                  <Text role="alert" tone="destructive">
                    {errors.form}
                  </Text>
                )}
                <FileUpload
                  label="File (max 16 MiB)"
                  accept="image/png,image/jpeg,image/gif,image/webp,application/pdf,text/plain,text/csv,application/json,application/zip"
                  maxSize={16 * 1024 * 1024}
                  value={files}
                  onValueChange={setFiles}
                  disabled={processing}
                />
                <Box render={<div {...stylex.props(styles.formGrid)} />}>
                  <Stack>
                    <Label htmlFor="media-name">Display name (optional)</Label>
                    <Input id="media-name" name="name" maxLength={255} />
                  </Stack>
                  <Stack>
                    <Label htmlFor="media-alt">Alternative text</Label>
                    <Input id="media-alt" name="altText" maxLength={500} />
                  </Stack>
                  <Stack>
                    <Label htmlFor="media-caption">Caption</Label>
                    <Input id="media-caption" name="caption" maxLength={1000} />
                  </Stack>
                  <Stack>
                    <Label htmlFor="media-folder">Folder</Label>
                    <FolderSelect
                      folders={folders}
                      value={currentFolder}
                      id="media-folder"
                    />
                  </Stack>
                </Box>
                <HStack>
                  <Button
                    type="submit"
                    disabled={processing || files.length === 0}
                  >
                    Upload file
                  </Button>
                </HStack>
              </Stack>
            )}
          </Form>
        </DialogPanel>
      </DialogPopup>
    </Dialog>
  )
}

export function MediaFoldersDialog({ folders }: { folders: MediaFolder[] }) {
  return (
    <Dialog>
      <DialogTrigger render={<Button variant="outline" />}>
        <FolderIcon size={16} aria-hidden />
        Manage folders
      </DialogTrigger>
      <DialogPopup frameTitle={<DialogTitle>Manage folders</DialogTitle>}>
        <DialogPanel>
          <Stack>
            <Form
              action="/dashboard/media/folders"
              errorBag="createFolder"
              method="post"
              resetOnSuccess
            >
              {({ errors, processing }) => (
                <Box render={<div {...stylex.props(styles.compactStack)} />}>
                  <Label htmlFor="media-folder-name">New folder name</Label>
                  <Box render={<div {...stylex.props(styles.folderFields)} />}>
                    <Input
                      id="media-folder-name"
                      name="name"
                      maxLength={120}
                      required
                    />
                    <Button
                      type="submit"
                      variant="outline"
                      disabled={processing}
                    >
                      Create folder
                    </Button>
                  </Box>
                  {(errors.form || errors.name) && (
                    <Text role="alert" tone="destructive">
                      {errors.form || errors.name}
                    </Text>
                  )}
                </Box>
              )}
            </Form>
            {folders.length === 0 ? (
              <Text tone="muted" size="small">
                No folders yet.
              </Text>
            ) : (
              <Box
                render={
                  <ul
                    aria-label="Folders"
                    {...stylex.props(styles.folderList)}
                  />
                }
              >
                {folders.map((folder) => (
                  <Box
                    key={folder.id}
                    render={<li {...stylex.props(styles.folderListItem)} />}
                  >
                    <Form
                      action={`/dashboard/media/folders/${folder.id}`}
                      errorBag={`delete-folder-${folder.id}`}
                      method="delete"
                    >
                      {({ errors, processing }) => (
                        <Box
                          render={
                            <div {...stylex.props(styles.compactStack)} />
                          }
                        >
                          <Box
                            render={
                              <div {...stylex.props(styles.splitActions)} />
                            }
                          >
                            <Text size="small">{folder.name}</Text>
                            <Button
                              type="submit"
                              size="sm"
                              variant="ghost"
                              aria-label={`Remove folder ${folder.name}`}
                              disabled={processing}
                            >
                              Remove
                            </Button>
                          </Box>
                          {errors.form && (
                            <Text role="alert" tone="destructive">
                              {errors.form}
                            </Text>
                          )}
                        </Box>
                      )}
                    </Form>
                  </Box>
                ))}
              </Box>
            )}
          </Stack>
        </DialogPanel>
      </DialogPopup>
    </Dialog>
  )
}

export function MediaFilterBar({
  currentFolder,
  folders,
  search,
  kind,
}: {
  currentFolder: string
  folders: MediaFolder[]
  search: string
  kind: string
}) {
  return (
    <Box render={<search aria-label="Media filters" />}>
      <Form action="/dashboard/media" method="get">
        {({ processing }) => (
          <Box render={<div {...stylex.props(styles.filters)} />}>
            <Box render={<div {...stylex.props(styles.searchField)} />}>
              <Input
                key={search}
                name="search"
                aria-label="Search media"
                defaultValue={search}
                placeholder="Search by asset name"
                maxLength={255}
              />
            </Box>
            <Select
              key={`folder-${currentFolder}`}
              name="folder"
              defaultValue={currentFolder}
            >
              <SelectTrigger
                aria-label="Filter by folder"
                xstyle={styles.filterSelect}
              >
                <SelectValue>
                  {(selected) =>
                    folders.find((folder) => folder.id === selected)?.name ??
                    "All folders"
                  }
                </SelectValue>
              </SelectTrigger>
              <SelectPopup>
                <SelectItem value="">All folders</SelectItem>
                {folders.map(({ id, name }) => (
                  <SelectItem key={id} value={id}>
                    {name}
                  </SelectItem>
                ))}
              </SelectPopup>
            </Select>
            <Select
              key={kind}
              name="kind"
              items={kindLabels}
              defaultValue={kind}
            >
              <SelectTrigger
                aria-label="Filter by asset kind"
                xstyle={styles.filterSelect}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectPopup>
                {Object.entries(kindLabels).map(([value, label]) => (
                  <SelectItem value={value} key={value}>
                    {label}
                  </SelectItem>
                ))}
              </SelectPopup>
            </Select>
            <Box render={<div {...stylex.props(styles.filterAction)} />}>
              <Button type="submit" variant="outline" disabled={processing}>
                Filter
              </Button>
            </Box>
          </Box>
        )}
      </Form>
    </Box>
  )
}

export function BulkMediaActionBar({
  selectedCount,
  selectedCsv,
  confirming,
  onRequestDelete,
  onCancel,
  onClear,
}: {
  selectedCount: number
  selectedCsv: string
  confirming: boolean
  onRequestDelete: () => void
  onCancel: () => void
  onClear: () => void
}) {
  return (
    <Box
      render={
        <section
          aria-label="Bulk media actions"
          {...stylex.props(styles.bulkMediaBar)}
        />
      }
    >
      <HStack>
        <Text>{selectedCount} selected</Text>
        {!confirming && (
          <Button size="sm" variant="destructive" onClick={onRequestDelete}>
            Delete selected
          </Button>
        )}
        <Button size="sm" variant="ghost" onClick={onClear}>
          Clear selection
        </Button>
      </HStack>
      {confirming && (
        <Form
          action="/dashboard/media/assets/bulk-delete"
          method="post"
          onSuccess={onClear}
        >
          {({ errors, processing }) => (
            <HStack>
              <input type="hidden" name="assetIdsCsv" value={selectedCsv} />
              <Text>
                Delete {selectedCount}{" "}
                {selectedCount === 1 ? "asset" : "assets"} permanently? Assets
                used by published content are protected.
              </Text>
              <Button
                size="sm"
                type="submit"
                variant="destructive"
                disabled={processing}
              >
                {processing ? "Deleting..." : "Confirm delete"}
              </Button>
              <Button
                size="sm"
                type="button"
                variant="ghost"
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

export function MediaAssetSelectableCard({
  asset,
  folders,
  selected,
  onToggleSelect,
}: {
  asset: MediaAsset
  folders: MediaFolder[]
  selected: boolean
  onToggleSelect: (id: string, checked: boolean) => void
}) {
  const handleChecked = useEventCallback(
    (checked: boolean | "indeterminate") => {
      onToggleSelect(asset.id, checked === true)
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.assetCardShell)} />}>
      <Box render={<div {...stylex.props(styles.assetSelectRow)} />}>
        <Label htmlFor={`select-media-${asset.id}`}>
          <Checkbox
            id={`select-media-${asset.id}`}
            aria-label={`Select ${asset.name}`}
            checked={selected}
            onCheckedChange={handleChecked}
          />
          Select
        </Label>
      </Box>
      <MediaAssetCard asset={asset} folders={folders} />
    </Box>
  )
}

export function MediaAssetCard({
  asset,
  folders,
}: {
  asset: MediaAsset
  folders: MediaFolder[]
}) {
  const [open, setOpen] = useState(false)
  const close = useEventCallback(() => setOpen(false))
  const assetPath = `/dashboard/media/assets/${asset.id}`
  const usage = asset.referenceCount ?? 0

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        aria-label={`Edit ${asset.name}`}
        render={<button type="button" {...stylex.props(styles.assetTile)} />}
      >
        <Box render={<span {...stylex.props(styles.thumbnail)} />}>
          {asset.isImage ? (
            <img
              src={asset.url}
              alt={asset.altText}
              loading="lazy"
              {...stylex.props(styles.thumbnailImage)}
            />
          ) : (
            <FileIcon size={26} aria-hidden />
          )}
        </Box>
        <Box render={<span {...stylex.props(styles.assetLabel)} />}>
          <Box render={<span {...stylex.props(styles.assetName)} />}>
            {asset.name}
          </Box>
          <Box render={<span {...stylex.props(styles.assetMeta)} />}>
            {formatBytes(asset.sizeBytes)}
            {asset.width > 0 ? ` · ${asset.width} × ${asset.height}` : ""}
          </Box>
        </Box>
      </DialogTrigger>
      <DialogPopup
        frameTitle={
          <DialogTitle>
            <Box render={<span {...stylex.props(styles.detailTitle)} />}>
              {asset.name}
            </Box>
          </DialogTitle>
        }
      >
        <DialogPanel>
          <Stack>
            {asset.isImage && (
              <img
                src={asset.url}
                alt={asset.altText}
                {...stylex.props(styles.detailImage)}
              />
            )}
            <Text size="small" tone="muted">
              {asset.mimeType} · {formatBytes(asset.sizeBytes)}
              {usage > 0 &&
                ` · Used in ${usage} ${usage === 1 ? "draft" : "drafts"}`}
            </Text>
            <Form
              action={assetPath}
              errorBag={`asset-${asset.id}`}
              method="patch"
              onSuccess={close}
            >
              {({ errors, processing }) => (
                <Stack>
                  {errors.form && (
                    <Text role="alert" tone="destructive">
                      {errors.form}
                    </Text>
                  )}
                  <Label htmlFor="asset-edit-name">Display name</Label>
                  <Input
                    id="asset-edit-name"
                    name="name"
                    defaultValue={asset.name}
                    maxLength={255}
                    required
                  />
                  <Label htmlFor="asset-edit-alt">Alternative text</Label>
                  <Input
                    id="asset-edit-alt"
                    name="altText"
                    defaultValue={asset.altText}
                    maxLength={500}
                  />
                  <Label htmlFor="asset-edit-caption">Caption</Label>
                  <Input
                    id="asset-edit-caption"
                    name="caption"
                    defaultValue={asset.caption}
                    maxLength={1000}
                  />
                  <Label htmlFor="asset-edit-folder">Folder</Label>
                  <FolderSelect
                    folders={folders}
                    value={asset.folderId}
                    id="asset-edit-folder"
                  />
                  <HStack>
                    <Button type="submit" disabled={processing}>
                      Save details
                    </Button>
                  </HStack>
                </Stack>
              )}
            </Form>
            <Box render={<div {...stylex.props(styles.splitActions)} />}>
              <Button
                size="sm"
                variant="outline"
                render={
                  <a
                    aria-label="Open file (opens in a new tab)"
                    href={asset.url}
                    rel="noreferrer"
                    target="_blank"
                  />
                }
              >
                Open file
              </Button>
              <Form
                action={assetPath}
                errorBag={`delete-asset-${asset.id}`}
                method="delete"
              >
                {({ errors, processing }) => (
                  <Stack>
                    <Button
                      type="submit"
                      size="sm"
                      variant="outline"
                      disabled={processing}
                    >
                      Delete asset
                    </Button>
                    {errors.form && (
                      <Text role="alert" tone="destructive">
                        {errors.form}
                      </Text>
                    )}
                  </Stack>
                )}
              </Form>
            </Box>
          </Stack>
        </DialogPanel>
      </DialogPopup>
    </Dialog>
  )
}

export { MediaLibrary as default }

const styles = stylex.create({
  compactStack: { display: "grid", gap: "0.5rem" },
  bulkMediaBar: {
    display: "grid",
    gap: "0.5rem",
    padding: "0.75rem 1rem",
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
    backgroundColor: tokens["--card"],
  },
  assetCardShell: {
    display: "grid",
    gap: "0.25rem",
    minInlineSize: 0,
  },
  assetSelectRow: {
    display: "flex",
    alignItems: "center",
    paddingInline: "0.25rem",
  },
  headerActions: { display: "flex", flexWrap: "wrap", gap: "0.5rem" },
  filters: {
    display: "grid",
    gridTemplateColumns: {
      default: "minmax(0, 1fr) minmax(0, 1fr)",
      "@media (min-width: 450px)": "minmax(9rem, 1fr) minmax(9rem, 1fr) auto",
      "@media (min-width: 960px)": "minmax(12rem, 1fr) 10rem 10rem auto",
      "@media (max-width: 350px)": "minmax(0, 1fr)",
    },
    gap: "0.5rem",
    alignItems: "center",
  },
  searchField: {
    gridColumn: { default: "1 / -1", "@media (min-width: 960px)": "auto" },
  },
  filterSelect: { inlineSize: "100%" },
  filterAction: {
    display: "grid",
    gridColumn: { default: "1 / -1", "@media (min-width: 450px)": "auto" },
    justifyItems: "end",
  },
  libraryEmpty: {
    backgroundColor: tokens["--muted"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
  },
  folderFields: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    gap: "0.5rem",
  },
  folderList: { margin: 0, padding: 0, listStyle: "none" },
  folderListItem: {
    borderBlockStartStyle: "solid",
    borderBlockStartWidth: 1,
    borderBlockStartColor: tokens["--card-border"],
    paddingBlock: "0.35rem",
  },
  formGrid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 14rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  grid: {
    display: "grid",
    gridTemplateColumns: {
      default: "repeat(auto-fill, minmax(min(100%, 9rem), 1fr))",
      "@media (min-width: 720px)":
        "repeat(auto-fill, minmax(min(100%, 12rem), 1fr))",
    },
    gap: "0.75rem",
  },
  assetTile: {
    minInlineSize: 0,
    overflow: "hidden",
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: {
      default: tokens["--card-border"],
      ":hover": tokens["--muted-foreground"],
    },
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    cursor: "pointer",
    display: "grid",
    padding: 0,
    textAlign: "start",
    outlineColor: tokens["--ring"],
    outlineOffset: 2,
    outlineStyle: { default: "none", ":focus-visible": "solid" },
    outlineWidth: 2,
  },
  thumbnail: {
    display: "grid",
    placeItems: "center",
    position: "relative",
    aspectRatio: "4 / 3",
    overflow: "hidden",
    backgroundColor: tokens["--muted"],
    color: tokens["--muted-foreground"],
  },
  thumbnailImage: {
    position: "absolute",
    inset: 0,
    inlineSize: "100%",
    blockSize: "100%",
    minBlockSize: 0,
    objectFit: "cover",
  },
  assetLabel: {
    display: "grid",
    gap: "0.15rem",
    padding: "0.65rem 0.75rem",
    minInlineSize: 0,
  },
  assetName: {
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    fontSize: "0.875rem",
    fontWeight: 600,
  },
  assetMeta: { fontSize: "0.75rem", color: tokens["--muted-foreground"] },
  detailTitle: { display: "block", overflowWrap: "anywhere" },
  detailImage: {
    inlineSize: "100%",
    maxBlockSize: "14rem",
    objectFit: "contain",
    borderRadius: tokens["--radius-sm"],
    backgroundColor: tokens["--muted"],
  },
  splitActions: {
    display: "flex",
    gap: "0.5rem",
    alignItems: "start",
    justifyContent: "space-between",
    flexWrap: "wrap",
  },
})
