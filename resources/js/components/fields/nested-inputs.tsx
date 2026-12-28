import type { ComponentType } from "react"

import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"

import type {
  Field,
  FieldLayout,
  FieldValue,
  JsonValue,
  MediaAsset,
  RelationOption,
} from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { isFieldVisible } from "@/lib/field-kinds"
import { isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

export interface ChildFieldControlProps {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  error?: string
  allErrors?: Record<string, string>
  errorPath?: string
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
}

export interface NestedInputProps {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  allErrors?: Record<string, string>
  errorPath?: string
  relationOptions?: Record<string, RelationOption[]>
  mediaAssets?: MediaAsset[]
  ChildControl: ComponentType<ChildFieldControlProps>
}

interface ParsedRepeaterRow {
  id: string
  values: Record<string, FieldValue>
}

interface ParsedFlexibleBlock {
  id: string
  layout: string
  values: Record<string, FieldValue>
}

const emptyFields: Field[] = []

function readRecord(value: FieldValue | undefined): Record<string, FieldValue> {
  if (value instanceof Object && !Array.isArray(value)) return value

  return {}
}

function readRepeaterRows(value: FieldValue | undefined): ParsedRepeaterRow[] {
  if (!Array.isArray(value)) return []

  const rows: ParsedRepeaterRow[] = []

  for (const item of value) {
    if (item instanceof Object && !Array.isArray(item) && isString(item.id)) {
      rows.push({ id: item.id, values: readRecord(item.values) })
    }
  }

  return rows
}

function readFlexibleBlocks(
  value: FieldValue | undefined,
): ParsedFlexibleBlock[] {
  if (!Array.isArray(value)) return []

  const blocks: ParsedFlexibleBlock[] = []

  for (const item of value) {
    if (
      item instanceof Object &&
      !Array.isArray(item) &&
      isString(item.id) &&
      isString(item.layout)
    ) {
      blocks.push({
        id: item.id,
        layout: item.layout,
        values: readRecord(item.values),
      })
    }
  }

  return blocks
}

function serializeRepeaterRows(rows: ParsedRepeaterRow[]): JsonValue {
  return rows.map((row) => ({ id: row.id, values: row.values }))
}

function serializeFlexibleBlocks(blocks: ParsedFlexibleBlock[]): JsonValue {
  return blocks.map((block) => ({
    id: block.id,
    layout: block.layout,
    values: block.values,
  }))
}

function childErrorPath(basePath: string | undefined, segment: string): string {
  return basePath ? `${basePath}.${segment}` : segment
}

export function NestedFieldScope({
  fields,
  values,
  controlPrefix,
  errorPrefix,
  allErrors,
  relationOptions,
  preview,
  onChangeValue,
  ChildControl,
}: {
  fields: Field[]
  values: Record<string, FieldValue>
  controlPrefix: string
  errorPrefix?: string
  allErrors?: Record<string, string>
  relationOptions?: Record<string, RelationOption[]>
  preview?: boolean
  onChangeValue: (childId: string, next: FieldValue) => void
  ChildControl: ComponentType<ChildFieldControlProps>
}) {
  return (
    <Stack>
      {fields.map((child) => {
        if (!isFieldVisible(child, fields, values)) return null

        const path = childErrorPath(errorPrefix, child.key)

        return (
          <NestedFieldItem
            key={child.id || child.key}
            field={child}
            value={values[child.id]}
            controlId={`${controlPrefix}-${child.id || child.key}`}
            error={allErrors?.[path]}
            allErrors={allErrors}
            errorPath={path}
            relationOptions={relationOptions}
            preview={preview}
            onChangeValue={onChangeValue}
            ChildControl={ChildControl}
          />
        )
      })}
    </Stack>
  )
}

export function NestedFieldItem({
  field,
  value,
  controlId,
  error,
  allErrors,
  errorPath,
  relationOptions,
  preview,
  onChangeValue,
  ChildControl,
}: {
  field: Field
  value: FieldValue | undefined
  controlId: string
  error?: string
  allErrors?: Record<string, string>
  errorPath: string
  relationOptions?: Record<string, RelationOption[]>
  preview?: boolean
  onChangeValue: (childId: string, next: FieldValue) => void
  ChildControl: ComponentType<ChildFieldControlProps>
}) {
  const handleChange = useEventCallback((next: FieldValue) => {
    onChangeValue(field.id, next)
  })

  return (
    <ChildControl
      field={field}
      value={value}
      controlId={controlId}
      error={error}
      allErrors={allErrors}
      errorPath={errorPath}
      relationOptions={relationOptions}
      preview={preview}
      onChange={handleChange}
    />
  )
}

export function GroupFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  allErrors,
  errorPath,
  relationOptions,
  ChildControl,
}: NestedInputProps) {
  const children = field.fields ?? emptyFields
  const current = readRecord(value)

  const changeChild = useEventCallback((childId: string, next: FieldValue) => {
    const updated = { ...current }

    if (next === null) delete updated[childId]
    else updated[childId] = next

    onChange?.(updated)
  })

  return (
    <Box render={<div {...stylex.props(styles.container)} />}>
      {children.length === 0 ? (
        <Text tone="muted" size="small">
          No fields in this group.
        </Text>
      ) : (
        <NestedFieldScope
          fields={children}
          values={current}
          controlPrefix={controlId ?? `group-${field.id}`}
          errorPrefix={errorPath}
          allErrors={allErrors}
          relationOptions={relationOptions}
          preview={preview}
          onChangeValue={changeChild}
          ChildControl={ChildControl}
        />
      )}
    </Box>
  )
}

export function RepeaterFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  allErrors,
  errorPath,
  relationOptions,
  ChildControl,
}: NestedInputProps) {
  const children = field.fields ?? emptyFields
  const rows = readRepeaterRows(value)

  const addRow = useEventCallback(() => {
    onChange?.(serializeRepeaterRows([...rows, { id: nanoid(), values: {} }]))
  })

  const updateRow = useEventCallback(
    (rowId: string, childId: string, next: FieldValue) => {
      onChange?.(
        serializeRepeaterRows(
          rows.map((row) => {
            if (row.id !== rowId) return row

            const updated = { ...row.values }

            if (next === null) delete updated[childId]
            else updated[childId] = next

            return { ...row, values: updated }
          }),
        ),
      )
    },
  )

  const moveRow = useEventCallback((index: number, delta: number) => {
    const target = index + delta

    if (target < 0 || target >= rows.length) return

    const next = [...rows]
    const item = next[index]
    next.splice(index, 1)
    next.splice(target, 0, item)
    onChange?.(serializeRepeaterRows(next))
  })

  const removeRow = useEventCallback((rowId: string) => {
    onChange?.(serializeRepeaterRows(rows.filter((row) => row.id !== rowId)))
  })

  return (
    <Stack>
      {rows.length === 0 && (
        <Text tone="muted" size="small">
          No rows added yet.
        </Text>
      )}
      {rows.map((row, index) => (
        <RepeaterRowCard
          key={row.id}
          row={row}
          index={index}
          count={rows.length}
          fields={children}
          controlPrefix={`${controlId ?? field.id}-${row.id}`}
          errorPrefix={childErrorPath(errorPath, row.id)}
          allErrors={allErrors}
          relationOptions={relationOptions}
          preview={preview}
          onUpdate={updateRow}
          onMove={moveRow}
          onRemove={removeRow}
          ChildControl={ChildControl}
        />
      ))}
      {!preview && (
        <Box>
          <Button variant="outline" onClick={addRow}>
            Add {field.label || "row"} item
          </Button>
        </Box>
      )}
    </Stack>
  )
}

export function RepeaterRowCard({
  row,
  index,
  count,
  fields,
  controlPrefix,
  errorPrefix,
  allErrors,
  relationOptions,
  preview,
  onUpdate,
  onMove,
  onRemove,
  ChildControl,
}: {
  row: ParsedRepeaterRow
  index: number
  count: number
  fields: Field[]
  controlPrefix: string
  errorPrefix: string
  allErrors?: Record<string, string>
  relationOptions?: Record<string, RelationOption[]>
  preview?: boolean
  onUpdate: (rowId: string, childId: string, next: FieldValue) => void
  onMove: (index: number, delta: number) => void
  onRemove: (rowId: string) => void
  ChildControl: ComponentType<ChildFieldControlProps>
}) {
  const changeChild = useEventCallback((childId: string, next: FieldValue) => {
    onUpdate(row.id, childId, next)
  })

  const moveUp = useEventCallback(() => onMove(index, -1))
  const moveDown = useEventCallback(() => onMove(index, 1))
  const remove = useEventCallback(() => onRemove(row.id))

  return (
    <Box render={<section {...stylex.props(styles.container)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.header)} />}>
          <Heading render={<h3>Item {index + 1}</h3>} />
          {!preview && (
            <HStack>
              <Button
                size="sm"
                variant="outline"
                disabled={index === 0}
                onClick={moveUp}
              >
                Move up
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={index === count - 1}
                onClick={moveDown}
              >
                Move down
              </Button>
              <Button size="sm" variant="destructive-outline" onClick={remove}>
                Remove
              </Button>
            </HStack>
          )}
        </Box>
        <NestedFieldScope
          fields={fields}
          values={row.values}
          controlPrefix={controlPrefix}
          errorPrefix={errorPrefix}
          allErrors={allErrors}
          relationOptions={relationOptions}
          preview={preview}
          onChangeValue={changeChild}
          ChildControl={ChildControl}
        />
      </Stack>
    </Box>
  )
}

export function FlexibleFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  allErrors,
  errorPath,
  relationOptions,
  ChildControl,
}: NestedInputProps) {
  const layouts = field.layouts ?? []
  const layoutByKey = new Map(layouts.map((item) => [item.key, item]))
  const blocks = readFlexibleBlocks(value)

  const addLayoutBlock = useEventCallback((layoutKey: string) => {
    onChange?.(
      serializeFlexibleBlocks([
        ...blocks,
        { id: nanoid(), layout: layoutKey, values: {} },
      ]),
    )
  })

  const updateBlock = useEventCallback(
    (blockId: string, childId: string, next: FieldValue) => {
      onChange?.(
        serializeFlexibleBlocks(
          blocks.map((block) => {
            if (block.id !== blockId) return block

            const updated = { ...block.values }

            if (next === null) delete updated[childId]
            else updated[childId] = next

            return { ...block, values: updated }
          }),
        ),
      )
    },
  )

  const moveBlock = useEventCallback((index: number, delta: number) => {
    const target = index + delta

    if (target < 0 || target >= blocks.length) return

    const next = [...blocks]
    const item = next[index]
    next.splice(index, 1)
    next.splice(target, 0, item)
    onChange?.(serializeFlexibleBlocks(next))
  })

  const removeBlock = useEventCallback((blockId: string) => {
    onChange?.(
      serializeFlexibleBlocks(blocks.filter((block) => block.id !== blockId)),
    )
  })

  return (
    <Stack>
      {blocks.length === 0 && (
        <Text tone="muted" size="small">
          No layout blocks added yet.
        </Text>
      )}
      {blocks.map((block, index) => (
        <FlexibleBlockCard
          key={block.id}
          block={block}
          layout={layoutByKey.get(block.layout)}
          index={index}
          count={blocks.length}
          controlPrefix={`${controlId ?? field.id}-${block.id}`}
          errorPrefix={childErrorPath(errorPath, block.id)}
          allErrors={allErrors}
          relationOptions={relationOptions}
          preview={preview}
          onUpdate={updateBlock}
          onMove={moveBlock}
          onRemove={removeBlock}
          ChildControl={ChildControl}
        />
      ))}
      {!preview && layouts.length > 0 && (
        <Box render={<div {...stylex.props(styles.addBar)} />}>
          {layouts.map((layout) => (
            <AddLayoutButton
              key={layout.id || layout.key}
              layout={layout}
              onAdd={addLayoutBlock}
            />
          ))}
        </Box>
      )}
    </Stack>
  )
}

export function AddLayoutButton({
  layout,
  onAdd,
}: {
  layout: FieldLayout
  onAdd: (layoutKey: string) => void
}) {
  const handleAdd = useEventCallback(() => onAdd(layout.key))

  return (
    <Button variant="outline" onClick={handleAdd}>
      Add {layout.label || layout.key}
    </Button>
  )
}

export function FlexibleBlockCard({
  block,
  layout,
  index,
  count,
  controlPrefix,
  errorPrefix,
  allErrors,
  relationOptions,
  preview,
  onUpdate,
  onMove,
  onRemove,
  ChildControl,
}: {
  block: ParsedFlexibleBlock
  layout?: FieldLayout
  index: number
  count: number
  controlPrefix: string
  errorPrefix: string
  allErrors?: Record<string, string>
  relationOptions?: Record<string, RelationOption[]>
  preview?: boolean
  onUpdate: (blockId: string, childId: string, next: FieldValue) => void
  onMove: (index: number, delta: number) => void
  onRemove: (blockId: string) => void
  ChildControl: ComponentType<ChildFieldControlProps>
}) {
  const changeChild = useEventCallback((childId: string, next: FieldValue) => {
    onUpdate(block.id, childId, next)
  })

  const moveUp = useEventCallback(() => onMove(index, -1))
  const moveDown = useEventCallback(() => onMove(index, 1))
  const remove = useEventCallback(() => onRemove(block.id))

  return (
    <Box render={<section {...stylex.props(styles.container)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.header)} />}>
          <HStack>
            <Heading render={<h3>Block {index + 1}</h3>} />
            <Badge variant="outline">{layout?.label ?? block.layout}</Badge>
          </HStack>
          {!preview && (
            <HStack>
              <Button
                size="sm"
                variant="outline"
                disabled={index === 0}
                onClick={moveUp}
              >
                Move up
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={index === count - 1}
                onClick={moveDown}
              >
                Move down
              </Button>
              <Button size="sm" variant="destructive-outline" onClick={remove}>
                Remove
              </Button>
            </HStack>
          )}
        </Box>
        {layout ? (
          <NestedFieldScope
            fields={layout.fields}
            values={block.values}
            controlPrefix={controlPrefix}
            errorPrefix={errorPrefix}
            allErrors={allErrors}
            relationOptions={relationOptions}
            preview={preview}
            onChangeValue={changeChild}
            ChildControl={ChildControl}
          />
        ) : (
          <Text tone="destructive" size="small">
            Unknown layout “{block.layout}”.
          </Text>
        )}
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  container: {
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
    minInlineSize: 0,
  },
  header: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  addBar: {
    display: "flex",
    flexWrap: "wrap",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
})
