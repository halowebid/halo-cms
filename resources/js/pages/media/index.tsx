import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { MediaAsset, MediaFolder } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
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
  return (
    <Workspace title="Media library">
      <Stack>
        <Text tone="muted">
          Upload images and documents, organize folders, and reuse assets across
          entries.
        </Text>
        <MediaUploadForm currentFolder={currentFolder} folders={folders} />
        <MediaFoldersBar currentFolder={currentFolder} folders={folders} />
        <MediaFilterBar
          currentFolder={currentFolder}
          kind={kind}
          search={search}
        />
        {assets.length > 0 ? (
          <Box render={<div {...stylex.props(styles.grid)} />}>
            {assets.map((asset) => (
              <MediaAssetCard key={asset.id} asset={asset} folders={folders} />
            ))}
          </Box>
        ) : (
          <Text tone="muted">No media assets match this view yet.</Text>
        )}
      </Stack>
    </Workspace>
  )
}

export function MediaUploadForm({
  folders,
  currentFolder,
}: {
  folders: MediaFolder[]
  currentFolder: string
}) {
  const [files, setFiles] = useState<File[]>([])
  const resetFiles = useEventCallback(() => setFiles([]))

  const addFile = useEventCallback(
    (data: Record<string, string | File | null>) => ({
      ...data,
      file: files[0] ?? null,
    }),
  )

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Form
        action="/dashboard/media/assets"
        encType="multipart/form-data"
        errorBag="uploadMedia"
        method="post"
        resetOnSuccess
        onSuccess={resetFiles}
        transform={addFile}
      >
        {({ errors, processing }) => (
          <Stack>
            <Heading render={<h2>Upload asset</h2>} />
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
                <Select name="folderId" defaultValue={currentFolder}>
                  <SelectTrigger id="media-folder">
                    <SelectValue />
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
              </Stack>
            </Box>
            <HStack>
              <Button type="submit" disabled={processing || files.length === 0}>
                Upload file
              </Button>
            </HStack>
          </Stack>
        )}
      </Form>
    </Box>
  )
}

export function MediaFoldersBar({
  folders,
  currentFolder,
}: {
  folders: MediaFolder[]
  currentFolder: string
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Folders</h2>} />
        <HStack>
          <Button
            size="sm"
            variant={currentFolder === "" ? "default" : "outline"}
            render={<Link href="/dashboard/media" />}
          >
            All assets
          </Button>
          {folders.map((folder) => (
            <HStack key={folder.id}>
              <Button
                size="sm"
                variant={currentFolder === folder.id ? "default" : "outline"}
                render={<Link href={`/dashboard/media?folder=${folder.id}`} />}
              >
                {folder.name}
              </Button>
              <Form
                action={`/dashboard/media/folders/${folder.id}`}
                method="delete"
              >
                {({ processing }) => (
                  <Button
                    type="submit"
                    size="sm"
                    variant="ghost"
                    aria-label={`Remove folder ${folder.name}`}
                    disabled={processing}
                  >
                    Remove
                  </Button>
                )}
              </Form>
            </HStack>
          ))}
        </HStack>
        <Form
          action="/dashboard/media/folders"
          errorBag="createFolder"
          method="post"
          resetOnSuccess
        >
          {({ errors, processing }) => (
            <HStack>
              <Input
                name="name"
                aria-label="New folder name"
                placeholder="New folder name"
                maxLength={120}
                required
              />
              <Button type="submit" variant="outline" disabled={processing}>
                Create folder
              </Button>
              {errors.form && (
                <Text role="alert" tone="destructive">
                  {errors.form}
                </Text>
              )}
            </HStack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function MediaFilterBar({
  currentFolder,
  search,
  kind,
}: {
  currentFolder: string
  search: string
  kind: string
}) {
  return (
    <Form action="/dashboard/media" method="get">
      {({ processing }) => (
        <HStack>
          {currentFolder && (
            <input type="hidden" name="folder" value={currentFolder} />
          )}
          <Input
            name="search"
            aria-label="Search media"
            defaultValue={search}
            placeholder="Search by asset name"
          />
          <select
            name="kind"
            aria-label="Filter by asset kind"
            defaultValue={kind}
            {...stylex.props(styles.select)}
          >
            <option value="">All types</option>
            <option value="image">Images</option>
            <option value="file">Documents & files</option>
          </select>
          <Button type="submit" variant="outline" disabled={processing}>
            Filter
          </Button>
        </HStack>
      )}
    </Form>
  )
}

export function MediaAssetCard({
  asset,
  folders,
}: {
  asset: MediaAsset
  folders: MediaFolder[]
}) {
  return (
    <Box render={<article {...stylex.props(styles.card)} />}>
      <Stack>
        {asset.isImage ? (
          <img
            src={asset.url}
            alt={asset.altText || asset.name}
            width={asset.width > 0 ? asset.width : undefined}
            height={asset.height > 0 ? asset.height : undefined}
            {...stylex.props(styles.preview)}
          />
        ) : (
          <Box render={<div {...stylex.props(styles.filePlaceholder)} />}>
            <Badge variant="secondary">{asset.mimeType}</Badge>
          </Box>
        )}
        <Text variant="label">{asset.name}</Text>
        <HStack>
          <Text size="small" tone="muted">
            {formatBytes(asset.sizeBytes)}
            {asset.width > 0 ? ` · ${asset.width}x${asset.height}` : ""} ·{" "}
            {asset.mimeType}
          </Text>
          {(asset.referenceCount ?? 0) > 0 && (
            <Badge variant="secondary">
              Used in {asset.referenceCount}{" "}
              {asset.referenceCount === 1 ? "draft" : "drafts"}
            </Badge>
          )}
        </HStack>
        <Form
          action={`/dashboard/media/assets/${asset.id}`}
          errorBag={`asset-${asset.id}`}
          method="patch"
        >
          {({ processing }) => (
            <Stack>
              <Input
                name="name"
                aria-label={`Name for ${asset.name}`}
                defaultValue={asset.name}
                maxLength={255}
                required
              />
              <Input
                name="altText"
                aria-label={`Alternative text for ${asset.name}`}
                defaultValue={asset.altText}
                placeholder="Alternative text"
                maxLength={500}
              />
              <Input
                name="caption"
                aria-label={`Caption for ${asset.name}`}
                defaultValue={asset.caption}
                placeholder="Caption"
                maxLength={1000}
              />
              <select
                name="folderId"
                aria-label={`Folder for ${asset.name}`}
                defaultValue={asset.folderId}
                {...stylex.props(styles.select)}
              >
                <option value="">Library root</option>
                {folders.map((folder) => (
                  <option key={folder.id} value={folder.id}>
                    {folder.name}
                  </option>
                ))}
              </select>
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Save details
              </Button>
            </Stack>
          )}
        </Form>
        <HStack>
          <Button
            size="sm"
            variant="ghost"
            render={
              <a
                aria-label={`Open file ${asset.name}`}
                href={asset.url}
                rel="noreferrer"
                target="_blank"
              />
            }
          >
            Open file
          </Button>
          <Form action={`/dashboard/media/assets/${asset.id}`} method="delete">
            {({ processing }) => (
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Delete
              </Button>
            )}
          </Form>
        </HStack>
      </Stack>
    </Box>
  )
}

export { MediaLibrary as default }

const styles = stylex.create({
  card: {
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
    padding: "1rem",
  },
  formGrid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 14rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  grid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fill, minmax(min(100%, 18rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 4)`,
  },
  preview: {
    width: "100%",
    height: "10rem",
    objectFit: "cover",
    borderRadius: tokens["--radius"],
    backgroundColor: tokens["--muted"],
  },
  filePlaceholder: {
    height: "10rem",
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
    borderRadius: tokens["--radius"],
    backgroundColor: tokens["--muted"],
  },
  select: {
    borderColor: tokens["--input"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    backgroundColor: tokens["--background"],
    color: tokens["--foreground"],
    padding: "0.45rem 0.65rem",
    fontSize: "0.875rem",
  },
})
