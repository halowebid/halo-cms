import type { ChangeEvent } from "react"

import { Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { Field, FieldValue, MediaAsset } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

const emptyAssets: MediaAsset[] = []

function filterAssetsByKind(
  assets: MediaAsset[],
  kinds?: ("image" | "file")[],
): MediaAsset[] {
  if (!kinds || kinds.length === 0) return assets

  const allowed = new Set(kinds)

  return assets.filter((asset) =>
    asset.isImage ? allowed.has("image") : allowed.has("file"),
  )
}

function selectedIds(value: FieldValue | undefined, isMany: boolean): string[] {
  if (isMany) {
    if (!Array.isArray(value)) return []

    return value.filter((item): item is string => isString(item) && item !== "")
  }

  return isString(value) && value !== "" ? [value] : []
}

export function MediaFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  describedBy,
  mediaAssets = emptyAssets,
}: {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  describedBy?: string
  mediaAssets?: MediaAsset[]
}) {
  const isMany = field.constraints?.cardinality === "many"
  const options = filterAssetsByKind(mediaAssets, field.constraints?.mediaKinds)
  const byId = new Map(mediaAssets.map((asset) => [asset.id, asset]))
  const current = selectedIds(value, isMany)
  const selectedSet = new Set(current)

  const handleSingleSelect = useEventCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      onChange?.(event.target.value)
    },
  )

  const handleAddGallery = useEventCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      const picked = event.target.value

      if (!picked || selectedSet.has(picked)) return

      onChange?.([...current, picked])
      event.target.value = ""
    },
  )

  const removeAt = useEventCallback((index: number) => {
    const next = current.filter((_, i) => i !== index)

    onChange?.(isMany ? next : "")
  })

  const moveItem = useEventCallback((index: number, delta: number) => {
    const target = index + delta

    if (target < 0 || target >= current.length) return

    const next = [...current]
    const item = next[index]
    const other = next[target]

    if (!item || !other) return

    next[index] = other
    next[target] = item
    onChange?.(next)
  })

  if (preview) {
    return (
      <Text size="small" tone="muted">
        {isMany
          ? "Gallery picker (select and order media assets from the library)."
          : "Single media asset picker from the Media library."}
      </Text>
    )
  }

  return (
    <Stack>
      {current.length > 0 && (
        <Box render={<div {...stylex.props(styles.list)} />}>
          {current.map((assetId, index) => (
            <SelectedMediaRow
              key={assetId}
              asset={byId.get(assetId)}
              assetId={assetId}
              canMoveDown={isMany && index < current.length - 1}
              canMoveUp={isMany && index > 0}
              index={index}
              onMove={moveItem}
              onRemove={removeAt}
            />
          ))}
        </Box>
      )}
      {isMany ? (
        <select
          id={controlId}
          aria-describedby={describedBy}
          defaultValue=""
          onChange={handleAddGallery}
          {...stylex.props(styles.select)}
        >
          <option value="">Add asset from Media library...</option>
          {options
            .filter((asset) => !selectedSet.has(asset.id))
            .map((asset) => (
              <option key={asset.id} value={asset.id}>
                {asset.name} ({asset.mimeType})
              </option>
            ))}
        </select>
      ) : (
        <select
          id={controlId}
          aria-describedby={describedBy}
          value={current[0] ?? ""}
          onChange={handleSingleSelect}
          {...stylex.props(styles.select)}
        >
          <option value="">No asset selected</option>
          {options.map((asset) => (
            <option key={asset.id} value={asset.id}>
              {asset.name} ({asset.mimeType})
            </option>
          ))}
        </select>
      )}
      {options.length === 0 && (
        <Text size="small" tone="muted">
          No matching assets yet.{" "}
          <Link href="/dashboard/media">Open Media library</Link> to upload
          files.
        </Text>
      )}
    </Stack>
  )
}

export function SelectedMediaRow({
  asset,
  assetId,
  index,
  canMoveUp,
  canMoveDown,
  onMove,
  onRemove,
}: {
  asset?: MediaAsset
  assetId: string
  index: number
  canMoveUp: boolean
  canMoveDown: boolean
  onMove: (index: number, delta: number) => void
  onRemove: (index: number) => void
}) {
  const handleUp = useEventCallback(() => onMove(index, -1))
  const handleDown = useEventCallback(() => onMove(index, 1))
  const handleRemove = useEventCallback(() => onRemove(index))

  return (
    <Box render={<div {...stylex.props(styles.row)} />}>
      {asset?.isImage ? (
        <img
          src={asset.url}
          alt={asset.altText.length > 0 ? asset.altText : asset.name}
          width={48}
          height={48}
          {...stylex.props(styles.thumb)}
        />
      ) : (
        <Badge variant="secondary">{asset?.mimeType ?? "asset"}</Badge>
      )}
      <Stack>
        <Text variant="label">{asset?.name ?? assetId}</Text>
        {asset && asset.width > 0 && (
          <Text size="small" tone="muted">
            {asset.width}x{asset.height}
          </Text>
        )}
      </Stack>
      <HStack>
        {canMoveUp && (
          <Button type="button" size="sm" variant="ghost" onClick={handleUp}>
            Up
          </Button>
        )}
        {canMoveDown && (
          <Button type="button" size="sm" variant="ghost" onClick={handleDown}>
            Down
          </Button>
        )}
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={handleRemove}
        >
          Detach
        </Button>
      </HStack>
    </Box>
  )
}

const styles = stylex.create({
  list: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  row: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr) auto",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 2)`,
  },
  thumb: {
    width: "3rem",
    height: "3rem",
    objectFit: "cover",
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
