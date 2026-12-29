import type { ChangeEvent, MouseEvent } from "react"

import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"
import { useState } from "react"

import type {
  Field,
  FieldConstraints,
  FieldOption,
  TypeOption,
} from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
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
import { isMultiChoiceKind } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import { FieldIcon } from "./field-icon"
import { ItemBoundsInputs } from "./nested-constraints"

function parseOptionalInt(value: string): number | undefined {
  if (value.trim() === "") return undefined
  const parsed = Number.parseInt(value, 10)

  return Number.isNaN(parsed) ? undefined : parsed
}

function suggestOptionKey(label: string) {
  return label
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .slice(0, 64)
}

interface Props {
  localId: string
  field: Field
  constraints: FieldConstraints
  onPatch: (patch: Partial<FieldConstraints>) => void
}

export function DateConstraints({
  localId,
  field,
  constraints,
  allFields,
  onPatch,
}: Props & { allFields: { field: Field }[] }) {
  const changeMinDate = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ minDate: event.target.value || undefined })
    },
  )

  const changeMaxDate = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ maxDate: event.target.value || undefined })
    },
  )

  const changeNotBefore = useEventCallback((value: string | null) => {
    onPatch({
      notBeforeField: value === null || value === "" ? undefined : value,
    })
  })

  const peerFields = allFields
    .map((entry) => entry.field)
    .filter(
      (item) => item.kind === field.kind && item.key && item.key !== field.key,
    )

  return (
    <Box render={<div {...stylex.props(styles.grid)} />}>
      <Stack>
        <Label htmlFor={`field-mindate-${localId}`}>Earliest date</Label>
        <Input
          id={`field-mindate-${localId}`}
          type="date"
          value={constraints.minDate ?? ""}
          onChange={changeMinDate}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-maxdate-${localId}`}>Latest date</Label>
        <Input
          id={`field-maxdate-${localId}`}
          type="date"
          value={constraints.maxDate ?? ""}
          onChange={changeMaxDate}
        />
      </Stack>
      {peerFields.length > 0 && (
        <Stack>
          <Label htmlFor={`field-notbefore-${localId}`}>
            Must not be before
          </Label>
          <Select
            value={constraints.notBeforeField ?? ""}
            onValueChange={changeNotBefore}
          >
            <SelectTrigger id={`field-notbefore-${localId}`}>
              <SelectValue>
                {peerFields.find(
                  (item) => item.key === constraints.notBeforeField,
                )?.label ?? "No linked field"}
              </SelectValue>
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="">No linked field</SelectItem>
              {peerFields.map((item) => (
                <SelectItem key={item.key} value={item.key}>
                  {item.label || item.key}
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
        </Stack>
      )}
    </Box>
  )
}

export function ChoiceConstraints({
  localId,
  field,
  constraints,
  activeField,
  onPatch,
}: Props & { activeField?: Field }) {
  const options = constraints.options ?? []

  const [rowIds, setRowIds] = useState<string[]>(() =>
    options.map(() => nanoid()),
  )

  const lockedOptionKeys = new Set(
    (activeField?.constraints?.options ?? []).map((opt) => opt.key),
  )

  const addOption = useEventCallback(() => {
    const nextIndex = options.length + 1
    setRowIds([...rowIds, nanoid()])

    onPatch({
      options: [
        ...options,
        { key: `option_${nextIndex}`, label: `Option ${nextIndex}` },
      ],
    })
  })

  const updateOption = useEventCallback((index: number, next: FieldOption) => {
    onPatch({
      options: options.map((opt, idx) => (idx === index ? next : opt)),
    })
  })

  const removeOption = useEventCallback((index: number) => {
    setRowIds(rowIds.filter((_, idx) => idx !== index))

    onPatch({
      options: options.filter((_, idx) => idx !== index),
    })
  })

  return (
    <Stack>
      <Text variant="label">Options</Text>
      {options.length === 0 && (
        <Text tone="muted" size="small">
          Add at least one option before saving.
        </Text>
      )}
      {options.map((opt, index) => (
        <ChoiceOptionRow
          key={rowIds[index] ?? opt.key}
          localId={localId}
          index={index}
          option={opt}
          locked={lockedOptionKeys.has(opt.key)}
          onUpdate={updateOption}
          onRemove={removeOption}
        />
      ))}
      <Box>
        <Button variant="outline" onClick={addOption}>
          Add option
        </Button>
      </Box>
      {isMultiChoiceKind(field.kind) && (
        <ItemBoundsInputs
          localId={`choice-${localId}`}
          minLabel="Min selections"
          maxLabel="Max selections"
          constraints={constraints}
          onPatch={onPatch}
        />
      )}
    </Stack>
  )
}

export function ChoiceOptionRow({
  localId,
  index,
  option,
  locked,
  onUpdate,
  onRemove,
}: {
  localId: string
  index: number
  option: FieldOption
  locked: boolean
  onUpdate: (index: number, next: FieldOption) => void
  onRemove: (index: number) => void
}) {
  const changeLabel = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const label = event.target.value

      onUpdate(index, {
        label,
        key: locked ? option.key : option.key || suggestOptionKey(label),
      })
    },
  )

  const changeKey = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onUpdate(index, { ...option, key: event.target.value })
  })

  const remove = useEventCallback(() => {
    onRemove(index)
  })

  return (
    <Box render={<div {...stylex.props(styles.optionRow)} />}>
      <Stack>
        <Label htmlFor={`opt-label-${localId}-${index}`}>Label</Label>
        <Input
          id={`opt-label-${localId}-${index}`}
          value={option.label}
          onChange={changeLabel}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`opt-key-${localId}-${index}`}>Key</Label>
        <Input
          id={`opt-key-${localId}-${index}`}
          value={option.key}
          disabled={locked}
          onChange={changeKey}
        />
      </Stack>
      <Button variant="destructive-outline" disabled={locked} onClick={remove}>
        Remove
      </Button>
    </Box>
  )
}

export function JsonConstraints({ localId, constraints, onPatch }: Props) {
  const changeRoot = useEventCallback((value: string | null) => {
    const next =
      value === "object" || value === "array" || value === "any"
        ? value
        : undefined

    onPatch({ jsonRoot: next })
  })

  const changeDepth = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ maxDepth: parseOptionalInt(event.target.value) })
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.grid)} />}>
      <Stack>
        <Label htmlFor={`field-jsonroot-${localId}`}>Allowed JSON root</Label>
        <Select
          value={constraints.jsonRoot ?? "any"}
          onValueChange={changeRoot}
        >
          <SelectTrigger id={`field-jsonroot-${localId}`}>
            <SelectValue />
          </SelectTrigger>
          <SelectPopup>
            <SelectItem value="any">Any JSON value</SelectItem>
            <SelectItem value="object">Object only</SelectItem>
            <SelectItem value="array">Array only</SelectItem>
          </SelectPopup>
        </Select>
      </Stack>
      <Stack>
        <Label htmlFor={`field-maxdepth-${localId}`}>Max nesting depth</Label>
        <Input
          id={`field-maxdepth-${localId}`}
          type="number"
          min={1}
          max={32}
          value={constraints.maxDepth ?? ""}
          placeholder="16"
          onChange={changeDepth}
        />
      </Stack>
    </Box>
  )
}

export function CardinalitySelect({
  id,
  label,
  oneLabel,
  manyLabel,
  value,
  locked,
  onChange,
}: {
  id: string
  label: string
  oneLabel: string
  manyLabel: string
  value: "one" | "many"
  locked: boolean
  onChange: (value: string | null) => void
}) {
  return (
    <Stack>
      <Label htmlFor={id}>{label}</Label>
      <Select value={value} disabled={locked} onValueChange={onChange}>
        <SelectTrigger id={id}>
          <SelectValue>{value === "many" ? manyLabel : oneLabel}</SelectValue>
        </SelectTrigger>
        <SelectPopup>
          <SelectItem value="one">{oneLabel}</SelectItem>
          <SelectItem value="many">{manyLabel}</SelectItem>
        </SelectPopup>
      </Select>
    </Stack>
  )
}

export const relationPatterns = [
  {
    label: "One-to-one",
    cardinality: "one",
    inverseCardinality: "one",
    example: "One profile has one account; one account has one profile.",
  },
  {
    label: "One-to-many",
    cardinality: "many",
    inverseCardinality: "one",
    example: "One author has many posts; each post has one author.",
  },
  {
    label: "Many-to-one",
    cardinality: "one",
    inverseCardinality: "many",
    example: "Each post has one author; one author has many posts.",
  },
  {
    label: "Many-to-many",
    cardinality: "many",
    inverseCardinality: "many",
    example: "One post has many tags; one tag has many posts.",
  },
] as const

function relationExample(
  pattern: (typeof relationPatterns)[number],
  source: string,
  target?: TypeOption,
) {
  if (!target) return pattern.example

  const forward =
    pattern.cardinality === "many"
      ? `many ${target.plural}`
      : `one ${target.label}`

  const reverse =
    pattern.inverseCardinality === "many"
      ? `many ${source} entries`
      : `one ${source}`

  return `Each ${source} can link to ${forward}. Each ${target.label} can link back to ${reverse}.`
}

export function RelationTarget({
  localId,
  sourceName,
  target,
  constraints,
  types,
  locked,
  onPatch,
}: Pick<Props, "localId" | "constraints" | "onPatch"> & {
  sourceName: string
  target?: TypeOption
  types: TypeOption[]
  locked: boolean
}) {
  const changeTarget = useEventCallback((value: string | null) => {
    onPatch({ targetTypeKey: value ?? undefined })
  })

  return (
    <>
      {" "}
      <Stack>
        <Label htmlFor={`rel-target-${localId}`}>
          What should this {sourceName} link to?
        </Label>
        <Select
          value={constraints.targetTypeKey ?? ""}
          disabled={locked}
          onValueChange={changeTarget}
        >
          <SelectTrigger id={`rel-target-${localId}`}>
            <SelectValue>
              {target?.plural ??
                constraints.targetTypeKey ??
                "Choose post type"}
            </SelectValue>
          </SelectTrigger>
          <SelectPopup>
            {types.map((item) => (
              <SelectItem key={item.key} value={item.key}>
                {item.plural} ({item.key})
              </SelectItem>
            ))}
          </SelectPopup>
        </Select>
      </Stack>
      {types.length === 0 && (
        <Text size="small" tone="muted">
          Give this post type a name and key first, or activate another post
          type to link to it.
        </Text>
      )}
    </>
  )
}

const emptyTypes: TypeOption[] = []

export function RelationConstraints({
  sourceLabel = "entry",
  localId,
  field,
  constraints,
  availableTypes,
  locked,
  onPatch,
}: Props & {
  sourceLabel?: string
  availableTypes?: TypeOption[]
  locked: boolean
}) {
  const types = availableTypes ?? emptyTypes
  const cardinality = constraints.cardinality ?? "one"
  const bidirectional = constraints.inverseCardinality !== undefined

  const target = types.find((item) => item.key === constraints.targetTypeKey)
  const sourceName = sourceLabel.trim() || "entry"

  const selectedPattern = relationPatterns.find(
    (item) =>
      item.cardinality === cardinality &&
      item.inverseCardinality === constraints.inverseCardinality,
  )

  const changeInverseKey = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ inverseKey: event.target.value })
    },
  )

  const changePattern = useEventCallback(
    (event: MouseEvent<HTMLButtonElement>) => {
      const pattern = relationPatterns.find(
        (item) => item.label === event.currentTarget.value,
      )

      if (!pattern) return

      onPatch({
        cardinality: pattern.cardinality,
        inverseCardinality: pattern.inverseCardinality,
        inverseKey: constraints.inverseKey ?? "",
        minItems: undefined,
        maxItems: undefined,
      })
    },
  )

  const changeCardinality = useEventCallback((value: string | null) => {
    if (value === "one" || value === "many")
      onPatch({ cardinality: value, minItems: undefined, maxItems: undefined })
  })

  return (
    <Stack>
      <RelationTarget
        localId={localId}
        sourceName={sourceName}
        target={target}
        constraints={constraints}
        types={types}
        locked={locked}
        onPatch={onPatch}
      />
      {!field.localized && (
        <Stack>
          <Text variant="label">How many links can each entry have?</Text>
          {!target && (
            <Text tone="muted" size="small">
              Choose a post type above to see examples with your own names.
            </Text>
          )}
          <Box render={<div {...stylex.props(styles.patterns)} />}>
            {relationPatterns.map((pattern) => (
              <Stack key={pattern.label}>
                <Button
                  variant={pattern === selectedPattern ? "default" : "outline"}
                  disabled={locked}
                  aria-pressed={pattern === selectedPattern}
                  value={pattern.label}
                  onClick={changePattern}
                >
                  <FieldIcon kind="relation" constraints={pattern} />
                  {pattern.label}
                </Button>
                <Text tone="muted" size="small">
                  {relationExample(pattern, sourceName, target)}
                </Text>
              </Stack>
            ))}
          </Box>
        </Stack>
      )}
      {!bidirectional && (
        <Text tone="muted" size="small">
          This relation is unidirectional. Select a pattern to add a reverse
          relation.
        </Text>
      )}
      {!bidirectional && (
        <CardinalitySelect
          id={`rel-card-${localId}`}
          label="Targets per source"
          oneLabel="One entry"
          manyLabel="Many entries"
          value={cardinality}
          locked={locked}
          onChange={changeCardinality}
        />
      )}
      <Box render={<div {...stylex.props(styles.grid)} />}>
        {bidirectional && (
          <Stack>
            <Label htmlFor={`rel-inverse-${localId}`}>
              Link back from {target?.plural ?? "the other post type"}
            </Label>
            <Input
              id={`rel-inverse-${localId}`}
              value={constraints.inverseKey ?? ""}
              placeholder="e.g. posts"
              disabled={locked}
              onChange={changeInverseKey}
            />
            <Text tone="muted" size="small">
              This key names the field where editors can see and change links
              back to {sourceName} entries.
            </Text>
          </Stack>
        )}
      </Box>
      {cardinality === "many" && (
        <ItemBoundsInputs
          localId={`rel-${localId}`}
          minLabel="Min related entries"
          maxLabel="Max related entries"
          constraints={constraints}
          onPatch={onPatch}
        />
      )}
    </Stack>
  )
}

export function MediaConstraints({
  localId,
  constraints,
  locked,
  onPatch,
}: Props & { locked: boolean }) {
  const cardinality = constraints.cardinality ?? "one"
  const kinds = constraints.mediaKinds ?? []

  const kindChoice =
    kinds.length === 1 && kinds[0] === "image"
      ? "image"
      : kinds.length === 1 && kinds[0] === "file"
        ? "file"
        : "any"

  const changeCardinality = useEventCallback((value: string | null) => {
    if (value === "one" || value === "many") onPatch({ cardinality: value })
  })

  const changeKind = useEventCallback((value: string | null) => {
    if (value === "image") onPatch({ mediaKinds: ["image"] })
    else if (value === "file") onPatch({ mediaKinds: ["file"] })
    else onPatch({ mediaKinds: undefined })
  })

  return (
    <Stack>
      <Box render={<div {...stylex.props(styles.grid)} />}>
        <CardinalitySelect
          id={`media-card-${localId}`}
          label="Selection"
          oneLabel="Single asset"
          manyLabel="Gallery (multiple)"
          value={cardinality}
          locked={locked}
          onChange={changeCardinality}
        />
        <Stack>
          <Label htmlFor={`media-kind-${localId}`}>Allowed asset types</Label>
          <Select value={kindChoice} onValueChange={changeKind}>
            <SelectTrigger id={`media-kind-${localId}`}>
              <SelectValue>
                {kindChoice === "image"
                  ? "Images only"
                  : kindChoice === "file"
                    ? "Documents & files only"
                    : "Any allowed media"}
              </SelectValue>
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="any">Any allowed media</SelectItem>
              <SelectItem value="image">Images only</SelectItem>
              <SelectItem value="file">Documents & files only</SelectItem>
            </SelectPopup>
          </Select>
        </Stack>
      </Box>
      {cardinality === "many" && (
        <ItemBoundsInputs
          localId={`media-${localId}`}
          minLabel="Min assets"
          maxLabel="Max assets"
          constraints={constraints}
          onPatch={onPatch}
        />
      )}
    </Stack>
  )
}

export function RichTextConstraints({ localId, constraints, onPatch }: Props) {
  const preset = constraints.editorPreset ?? "article"

  const changePreset = useEventCallback((value: string | null) => {
    if (value === "compact" || value === "article" || value === "page") {
      onPatch({ editorPreset: value })
    }
  })

  return (
    <Stack>
      <Label htmlFor={`rt-preset-${localId}`}>Editor preset</Label>
      <Select value={preset} onValueChange={changePreset}>
        <SelectTrigger id={`rt-preset-${localId}`}>
          <SelectValue>
            {preset === "compact"
              ? "Compact (paragraphs, inline marks, links)"
              : preset === "page"
                ? "Page (article + dividers and full structure)"
                : "Article (headings, lists, quotes, code, tables, images)"}
          </SelectValue>
        </SelectTrigger>
        <SelectPopup>
          <SelectItem value="compact">
            Compact (paragraphs, inline marks, links)
          </SelectItem>
          <SelectItem value="article">
            Article (headings, lists, quotes, code, tables, images)
          </SelectItem>
          <SelectItem value="page">
            Page (article + dividers and full structure)
          </SelectItem>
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
  patterns: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 11rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  optionRow: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) minmax(0, 1fr) auto",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "end",
  },
})
