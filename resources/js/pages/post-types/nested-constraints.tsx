import type { ChangeEvent } from "react"

import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"
import { useState } from "react"

import type {
  ConditionOperator,
  Field,
  FieldCondition,
  FieldConstraints,
  FieldKind,
  FieldLayout,
} from "@/types/content"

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
import { useEventCallback } from "@/hooks/use-event-callback"
import { fieldKindLabel, fieldKinds, isContainerKind } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import { FieldIcon, IconLabel } from "./field-icon"

const operators: { value: ConditionOperator; label: string }[] = [
  { value: "equals", label: "Equals" },
  { value: "not_equals", label: "Does not equal" },
  { value: "present", label: "Has a value" },
  { value: "empty", label: "Is empty" },
  { value: "selected", label: "Includes selection" },
]

const nestedChildKinds = fieldKinds.filter(
  (item) => item.value !== "slug" && !isContainerKind(item.value),
)

function parseOptionalInt(value: string): number | undefined {
  if (value.trim() === "") return undefined
  const parsed = Number.parseInt(value, 10)

  return Number.isNaN(parsed) ? undefined : parsed
}

function suggestKey(label: string) {
  return label
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .replace(/^[^a-z]+/, "")
    .slice(0, 64)
}

export function ConditionEditor({
  localId,
  field,
  allFields,
  onUpdate,
}: {
  localId: string
  field: Field
  allFields: { field: Field }[]
  onUpdate: (change: Partial<Field>) => void
}) {
  const conditions = field.conditions ?? []

  const [rowIds, setRowIds] = useState<string[]>(() =>
    conditions.map(() => nanoid()),
  )

  const siblings = allFields
    .map((entry) => entry.field)
    .filter(
      (item) =>
        item.key &&
        item.key !== field.key &&
        !isContainerKind(item.kind) &&
        item.kind !== "json",
    )

  const addCondition = useEventCallback(() => {
    const first = siblings[0]

    if (!first) return

    setRowIds([...rowIds, nanoid()])

    onUpdate({
      conditions: [
        ...conditions,
        { fieldKey: first.key, operator: "equals", value: "" },
      ],
    })
  })

  const updateCondition = useEventCallback(
    (index: number, next: FieldCondition) => {
      onUpdate({
        conditions: conditions.map((item, idx) =>
          idx === index ? next : item,
        ),
      })
    },
  )

  const removeCondition = useEventCallback((index: number) => {
    setRowIds(rowIds.filter((_, idx) => idx !== index))
    const remaining = conditions.filter((_, idx) => idx !== index)

    onUpdate({
      conditions: remaining.length > 0 ? remaining : undefined,
    })
  })

  if (siblings.length === 0) return null

  return (
    <Stack>
      <Text variant="label">Visibility conditions</Text>
      {conditions.map((cond, index) => (
        <ConditionRow
          key={rowIds[index] ?? cond.fieldKey}
          localId={localId}
          index={index}
          condition={cond}
          allFields={allFields}
          excludeKey={field.key}
          onUpdate={updateCondition}
          onRemove={removeCondition}
        />
      ))}
      <Box>
        <Button size="sm" variant="outline" onClick={addCondition}>
          Add condition
        </Button>
      </Box>
    </Stack>
  )
}

export function ConditionRow({
  localId,
  index,
  condition,
  allFields,
  excludeKey,
  onUpdate,
  onRemove,
}: {
  localId: string
  index: number
  condition: FieldCondition
  allFields: { field: Field }[]
  excludeKey: string
  onUpdate: (index: number, next: FieldCondition) => void
  onRemove: (index: number) => void
}) {
  const siblings = allFields
    .map((entry) => entry.field)
    .filter(
      (item) =>
        item.key &&
        item.key !== excludeKey &&
        !isContainerKind(item.kind) &&
        item.kind !== "json",
    )

  const changeTarget = useEventCallback((value: string | null) => {
    if (value !== null) onUpdate(index, { ...condition, fieldKey: value })
  })

  const changeOperator = useEventCallback((value: ConditionOperator | null) => {
    if (value !== null) onUpdate(index, { ...condition, operator: value })
  })

  const changeValue = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onUpdate(index, { ...condition, value: event.target.value })
    },
  )

  const remove = useEventCallback(() => onRemove(index))

  const needsValue =
    condition.operator !== "empty" && condition.operator !== "present"

  return (
    <Box render={<div {...stylex.props(styles.conditionRow)} />}>
      <Stack>
        <Label htmlFor={`cond-field-${localId}-${index}`}>When field</Label>
        <Select value={condition.fieldKey} onValueChange={changeTarget}>
          <SelectTrigger id={`cond-field-${localId}-${index}`}>
            <SelectValue>
              {siblings.find((item) => item.key === condition.fieldKey)
                ?.label ?? condition.fieldKey}
            </SelectValue>
          </SelectTrigger>
          <SelectPopup>
            {siblings.map((item) => (
              <SelectItem key={item.key} value={item.key}>
                {item.label || item.key}
              </SelectItem>
            ))}
          </SelectPopup>
        </Select>
      </Stack>
      <Stack>
        <Label htmlFor={`cond-op-${localId}-${index}`}>Condition</Label>
        <Select value={condition.operator} onValueChange={changeOperator}>
          <SelectTrigger id={`cond-op-${localId}-${index}`}>
            <SelectValue>
              {operators.find((item) => item.value === condition.operator)
                ?.label ?? condition.operator}
            </SelectValue>
          </SelectTrigger>
          <SelectPopup>
            {operators.map((op) => (
              <SelectItem key={op.value} value={op.value}>
                {op.label}
              </SelectItem>
            ))}
          </SelectPopup>
        </Select>
      </Stack>
      {needsValue && (
        <Stack>
          <Label htmlFor={`cond-val-${localId}-${index}`}>Value</Label>
          <Input
            id={`cond-val-${localId}-${index}`}
            value={condition.value ?? ""}
            placeholder="true"
            onChange={changeValue}
          />
        </Stack>
      )}
      <Button size="sm" variant="destructive-outline" onClick={remove}>
        Remove
      </Button>
    </Box>
  )
}

export function GroupRepeaterEditor({
  localId,
  field,
  constraints,
  activeField,
  onUpdate,
  onPatchConstraints,
}: {
  localId: string
  field: Field
  constraints: FieldConstraints
  activeField?: Field
  onUpdate: (change: Partial<Field>) => void
  onPatchConstraints: (patch: Partial<FieldConstraints>) => void
}) {
  const children = field.fields ?? []

  const [childIds, setChildIds] = useState<string[]>(() =>
    children.map((child) => child.id || nanoid()),
  )

  const activeChildren = new Set(
    (activeField?.fields ?? []).map((child) => child.id),
  )

  const addChild = useEventCallback(() => {
    const nextIndex = children.length + 1
    setChildIds([...childIds, nanoid()])

    onUpdate({
      fields: [
        ...children,
        {
          id: "",
          key: `item_${nextIndex}`,
          label: `Field ${nextIndex}`,
          kind: "text",
          required: false,
        },
      ],
    })
  })

  const updateChild = useEventCallback((index: number, next: Field) => {
    onUpdate({
      fields: children.map((child, idx) => (idx === index ? next : child)),
    })
  })

  const removeChild = useEventCallback((index: number) => {
    setChildIds(childIds.filter((_, idx) => idx !== index))

    onUpdate({
      fields: children.filter((_, idx) => idx !== index),
    })
  })

  return (
    <Stack>
      {field.kind === "repeater" && (
        <ItemBoundsInputs
          localId={`rep-${localId}`}
          minLabel="Min rows"
          maxLabel="Max rows"
          constraints={constraints}
          onPatch={onPatchConstraints}
        />
      )}
      <Text variant="label">Nested fields</Text>
      {children.length === 0 && (
        <Text tone="muted" size="small">
          Add at least one child field before saving.
        </Text>
      )}
      {children.map((child, index) => (
        <NestedChildRow
          key={childIds[index] ?? child.id}
          localId={`${localId}-child-${index}`}
          index={index}
          child={child}
          locked={activeChildren.has(child.id)}
          onUpdate={updateChild}
          onRemove={removeChild}
        />
      ))}
      <Box>
        <Button size="sm" variant="outline" onClick={addChild}>
          Add child field
        </Button>
      </Box>
    </Stack>
  )
}

export function NestedChildRow({
  localId,
  index,
  child,
  locked,
  onUpdate,
  onRemove,
}: {
  localId: string
  index: number
  child: Field
  locked: boolean
  onUpdate: (index: number, next: Field) => void
  onRemove: (index: number) => void
}) {
  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const label = event.target.value

      onUpdate(index, {
        ...child,
        label,
        key: locked ? child.key : suggestKey(label) || child.key,
      })
    },
  )

  const changeKey = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onUpdate(index, { ...child, key: event.target.value })
  })

  const changeKind = useEventCallback((kind: FieldKind | null) => {
    if (kind !== null)
      onUpdate(index, { ...child, kind, constraints: undefined })
  })

  const changeRequired = useEventCallback((required: boolean) => {
    onUpdate(index, { ...child, required })
  })

  const remove = useEventCallback(() => onRemove(index))

  return (
    <Box render={<div {...stylex.props(styles.nestedRow)} />}>
      <Stack>
        <Label htmlFor={`nc-label-${localId}`}>Label</Label>
        <Input
          id={`nc-label-${localId}`}
          value={child.label}
          onChange={changeLabel}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`nc-key-${localId}`}>Key</Label>
        <Input
          id={`nc-key-${localId}`}
          value={child.key}
          disabled={locked}
          onChange={changeKey}
        />
      </Stack>
      <FieldKindSelect
        id={`nc-kind-${localId}`}
        label="Type"
        value={child.kind}
        options={nestedChildKinds}
        disabled={locked}
        onChange={changeKind}
      />
      <HStack>
        <Checkbox
          id={`nc-req-${localId}`}
          checked={child.required}
          disabled={locked && !child.required}
          onCheckedChange={changeRequired}
        />
        <Label htmlFor={`nc-req-${localId}`}>Required</Label>
      </HStack>
      <Button
        size="sm"
        variant="destructive-outline"
        disabled={locked}
        onClick={remove}
      >
        Remove
      </Button>
    </Box>
  )
}

export function FlexibleLayoutsEditor({
  localId,
  field,
  constraints,
  activeField,
  onUpdate,
  onPatchConstraints,
}: {
  localId: string
  field: Field
  constraints: FieldConstraints
  activeField?: Field
  onUpdate: (change: Partial<Field>) => void
  onPatchConstraints: (patch: Partial<FieldConstraints>) => void
}) {
  const layouts = field.layouts ?? []

  const [layoutIds, setLayoutIds] = useState<string[]>(() =>
    layouts.map((item) => item.id || nanoid()),
  )

  const activeLayouts = new Map(
    (activeField?.layouts ?? []).map((item) => [item.id, item]),
  )

  const addLayout = useEventCallback(() => {
    const nextIndex = layouts.length + 1
    setLayoutIds([...layoutIds, nanoid()])

    onUpdate({
      layouts: [
        ...layouts,
        {
          id: "",
          key: `layout_${nextIndex}`,
          label: `Layout ${nextIndex}`,
          fields: [
            {
              id: "",
              key: "heading",
              label: "Heading",
              kind: "text",
              required: false,
            },
          ],
        },
      ],
    })
  })

  const updateLayout = useEventCallback((index: number, next: FieldLayout) => {
    onUpdate({
      layouts: layouts.map((item, idx) => (idx === index ? next : item)),
    })
  })

  const removeLayout = useEventCallback((index: number) => {
    setLayoutIds(layoutIds.filter((_, idx) => idx !== index))

    onUpdate({
      layouts: layouts.filter((_, idx) => idx !== index),
    })
  })

  return (
    <Stack>
      <ItemBoundsInputs
        localId={`flex-${localId}`}
        minLabel="Min blocks"
        maxLabel="Max blocks"
        constraints={constraints}
        onPatch={onPatchConstraints}
      />
      <Text variant="label">Allowed layouts</Text>
      {layouts.length === 0 && (
        <Text tone="muted" size="small">
          Add at least one layout before saving.
        </Text>
      )}
      {layouts.map((layout, index) => (
        <FlexibleLayoutRow
          key={layoutIds[index] ?? layout.id}
          localId={`${localId}-layout-${index}`}
          index={index}
          layout={layout}
          activeLayout={activeLayouts.get(layout.id)}
          onUpdate={updateLayout}
          onRemove={removeLayout}
        />
      ))}
      <Box>
        <Button size="sm" variant="outline" onClick={addLayout}>
          Add layout
        </Button>
      </Box>
    </Stack>
  )
}

export function FlexibleLayoutRow({
  localId,
  index,
  layout,
  activeLayout,
  onUpdate,
  onRemove,
}: {
  localId: string
  index: number
  layout: FieldLayout
  activeLayout?: FieldLayout
  onUpdate: (index: number, next: FieldLayout) => void
  onRemove: (index: number) => void
}) {
  const locked = Boolean(activeLayout)

  const [childIds, setChildIds] = useState<string[]>(() =>
    layout.fields.map((child) => child.id || nanoid()),
  )

  const activeChildIds = new Set(
    (activeLayout?.fields ?? []).map((child) => child.id),
  )

  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const label = event.target.value

      onUpdate(index, {
        ...layout,
        label,
        key: locked ? layout.key : suggestKey(label) || layout.key,
      })
    },
  )

  const changeKey = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onUpdate(index, { ...layout, key: event.target.value })
  })

  const addChild = useEventCallback(() => {
    const nextIndex = layout.fields.length + 1
    setChildIds([...childIds, nanoid()])

    onUpdate(index, {
      ...layout,
      fields: [
        ...layout.fields,
        {
          id: "",
          key: `field_${nextIndex}`,
          label: `Field ${nextIndex}`,
          kind: "text",
          required: false,
        },
      ],
    })
  })

  const updateChild = useEventCallback((childIndex: number, next: Field) => {
    onUpdate(index, {
      ...layout,
      fields: layout.fields.map((child, idx) =>
        idx === childIndex ? next : child,
      ),
    })
  })

  const removeChild = useEventCallback((childIndex: number) => {
    setChildIds(childIds.filter((_, idx) => idx !== childIndex))

    onUpdate(index, {
      ...layout,
      fields: layout.fields.filter((_, idx) => idx !== childIndex),
    })
  })

  const remove = useEventCallback(() => onRemove(index))

  return (
    <Box render={<section {...stylex.props(styles.layoutCard)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.header)} />}>
          <Heading render={<h4>{layout.label || `Layout ${index + 1}`}</h4>} />
          <Button
            size="sm"
            variant="destructive-outline"
            disabled={locked}
            onClick={remove}
          >
            Remove layout
          </Button>
        </Box>
        <Box render={<div {...stylex.props(styles.grid)} />}>
          <Stack>
            <Label htmlFor={`fl-label-${localId}`}>Layout label</Label>
            <Input
              id={`fl-label-${localId}`}
              value={layout.label}
              onChange={changeLabel}
            />
          </Stack>
          <Stack>
            <Label htmlFor={`fl-key-${localId}`}>Layout key</Label>
            <Input
              id={`fl-key-${localId}`}
              value={layout.key}
              disabled={locked}
              onChange={changeKey}
            />
          </Stack>
        </Box>
        {layout.fields.map((child, childIndex) => (
          <NestedChildRow
            key={childIds[childIndex] ?? child.id}
            localId={`${localId}-f-${childIndex}`}
            index={childIndex}
            child={child}
            locked={activeChildIds.has(child.id)}
            onUpdate={updateChild}
            onRemove={removeChild}
          />
        ))}
        <Box>
          <Button size="sm" variant="outline" onClick={addChild}>
            Add layout field
          </Button>
        </Box>
      </Stack>
    </Box>
  )
}

export function ItemBoundsInputs({
  localId,
  minLabel,
  maxLabel,
  constraints,
  onPatch,
}: {
  localId: string
  minLabel: string
  maxLabel: string
  constraints: FieldConstraints
  onPatch: (patch: Partial<FieldConstraints>) => void
}) {
  const changeMin = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onPatch({ minItems: parseOptionalInt(event.target.value) })
  })

  const changeMax = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onPatch({ maxItems: parseOptionalInt(event.target.value) })
  })

  return (
    <Box render={<div {...stylex.props(styles.grid)} />}>
      <Stack>
        <Label htmlFor={`${localId}-min`}>{minLabel}</Label>
        <Input
          id={`${localId}-min`}
          type="number"
          min={0}
          value={constraints.minItems ?? ""}
          onChange={changeMin}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`${localId}-max`}>{maxLabel}</Label>
        <Input
          id={`${localId}-max`}
          type="number"
          min={1}
          value={constraints.maxItems ?? ""}
          onChange={changeMax}
        />
      </Stack>
    </Box>
  )
}

export function FieldKindSelect({
  id,
  label,
  value,
  options,
  disabled,
  onChange,
}: {
  id: string
  label: string
  value: FieldKind
  options: { value: FieldKind; label: string }[]
  disabled?: boolean
  onChange: (kind: FieldKind | null) => void
}) {
  return (
    <Stack>
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} disabled={disabled} onValueChange={onChange}>
        <SelectTrigger id={id}>
          <SelectValue>
            <IconLabel>
              <FieldIcon kind={value} /> {fieldKindLabel(value)}
            </IconLabel>
          </SelectValue>
        </SelectTrigger>
        <SelectPopup>
          {options.map((kind) => (
            <SelectItem key={kind.value} value={kind.value}>
              <IconLabel>
                <FieldIcon kind={kind.value} /> {kind.label}
              </IconLabel>
            </SelectItem>
          ))}
        </SelectPopup>
      </Select>
    </Stack>
  )
}

const styles = stylex.create({
  grid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 10rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  conditionRow: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 9rem), 1fr)) auto",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "end",
  },
  nestedRow: {
    display: "grid",
    gridTemplateColumns:
      "repeat(auto-fit, minmax(min(100%, 8rem), 1fr)) auto auto",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "end",
  },
  layoutCard: {
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
  header: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
})
