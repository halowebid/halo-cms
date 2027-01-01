import type { ChangeEvent } from "react"

import * as stylex from "@stylexjs/stylex"

import type { Field, FieldConstraints, TypeOption } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Checkbox } from "@/components/ui/checkbox"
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
import { isChoiceKind, supportsUnique } from "@/lib/field-kinds"
import { tokens } from "@/styles/tokens.stylex"

import {
  ConditionEditor,
  FlexibleLayoutsEditor,
  GroupRepeaterEditor,
} from "./nested-constraints"
import {
  ChoiceConstraints,
  DateConstraints,
  JsonConstraints,
  MediaConstraints,
  RelationConstraints,
  RichTextConstraints,
} from "./structured-constraints"

function cleanConstraints(
  next: FieldConstraints,
): FieldConstraints | undefined {
  const result: FieldConstraints = {}

  if (next.minLength !== undefined) result.minLength = next.minLength

  if (next.maxLength !== undefined) result.maxLength = next.maxLength

  if (next.pattern) result.pattern = next.pattern

  if (next.min !== undefined) result.min = next.min

  if (next.max !== undefined) result.max = next.max

  if (next.step !== undefined) result.step = next.step

  if (next.minDecimal) result.minDecimal = next.minDecimal

  if (next.maxDecimal) result.maxDecimal = next.maxDecimal

  if (next.scale !== undefined) result.scale = next.scale

  if (next.currencies && next.currencies.length > 0)
    result.currencies = next.currencies

  if (next.allowedSchemes && next.allowedSchemes.length > 0)
    result.allowedSchemes = next.allowedSchemes

  if (next.sourceKey) result.sourceKey = next.sourceKey

  if (next.options && next.options.length > 0) result.options = next.options

  if (next.minItems !== undefined) result.minItems = next.minItems

  if (next.maxItems !== undefined) result.maxItems = next.maxItems

  if (next.minDate) result.minDate = next.minDate

  if (next.maxDate) result.maxDate = next.maxDate

  if (next.notBeforeField) result.notBeforeField = next.notBeforeField

  if (next.jsonRoot) result.jsonRoot = next.jsonRoot

  if (next.maxDepth !== undefined) result.maxDepth = next.maxDepth

  if (next.targetTypeKey) result.targetTypeKey = next.targetTypeKey

  if (next.cardinality) result.cardinality = next.cardinality

  if (next.inverseKey !== undefined) result.inverseKey = next.inverseKey

  if (next.inverseCardinality)
    result.inverseCardinality = next.inverseCardinality

  if (next.mediaKinds && next.mediaKinds.length > 0)
    result.mediaKinds = next.mediaKinds

  if (next.editorPreset) result.editorPreset = next.editorPreset

  if (next.allowAlpha) result.allowAlpha = true

  if (next.palette && next.palette.length > 0) result.palette = next.palette

  if (next.units && next.units.length > 0) result.units = next.units

  if (next.formula) result.formula = next.formula

  return Object.keys(result).length > 0 ? result : undefined
}

function parseOptionalInt(value: string): number | undefined {
  if (value.trim() === "") return undefined
  const parsed = Number.parseInt(value, 10)

  return Number.isNaN(parsed) ? undefined : parsed
}

const emptyConstraints: FieldConstraints = {}

interface ConstraintEditorProps {
  localId: string
  field: Field
  constraints: FieldConstraints
  onPatch: (patch: Partial<FieldConstraints>) => void
}

export function FieldConstraintSettings({
  localId,
  field,
  allFields,
  availableTypes,
  activeField,
  uniqueLocked,
  onUpdate,
}: {
  localId: string
  field: Field
  allFields: { field: Field }[]
  availableTypes?: TypeOption[]
  activeField?: Field
  uniqueLocked: boolean
  onUpdate: (change: Partial<Field>) => void
}) {
  const constraints = field.constraints ?? emptyConstraints

  const patchConstraints = useEventCallback(
    (patch: Partial<FieldConstraints>) => {
      onUpdate({ constraints: cleanConstraints({ ...constraints, ...patch }) })
    },
  )

  const changeHelp = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onUpdate({ help: event.target.value || undefined })
    },
  )

  const changeTab = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onUpdate({ tab: event.target.value || undefined })
  })

  const changeUnique = useEventCallback((unique: boolean) => {
    onUpdate({ unique: unique || undefined })
  })

  return (
    <Stack>
      <Box render={<div {...stylex.props(styles.grid)} />}>
        <Stack>
          <Label htmlFor={`field-help-${localId}`}>Help text</Label>
          <Input
            id={`field-help-${localId}`}
            value={field.help ?? ""}
            placeholder="Optional instructions shown to editors"
            onChange={changeHelp}
          />
        </Stack>
        <Stack>
          <Label htmlFor={`field-tab-${localId}`}>Tab section</Label>
          <Input
            id={`field-tab-${localId}`}
            value={field.tab ?? ""}
            placeholder="Optional tab label (e.g. SEO)"
            onChange={changeTab}
          />
        </Stack>
      </Box>
      {supportsUnique(field.kind) && field.kind !== "slug" && (
        <HStack>
          <Checkbox
            id={`unique-${localId}`}
            checked={Boolean(field.unique)}
            disabled={uniqueLocked}
            onCheckedChange={changeUnique}
          />
          <Label htmlFor={`unique-${localId}`}>Unique value</Label>
        </HStack>
      )}
      {field.kind !== "relation" && (
        <ScalarConstraintSection
          localId={localId}
          field={field}
          constraints={constraints}
          allFields={allFields}
          availableTypes={availableTypes}
          activeField={activeField}
          onPatch={patchConstraints}
        />
      )}
      <NestedConstraintSection
        localId={localId}
        field={field}
        constraints={constraints}
        activeField={activeField}
        onUpdate={onUpdate}
        onPatch={patchConstraints}
      />
      <ConditionEditor
        localId={localId}
        field={field}
        allFields={allFields}
        onUpdate={onUpdate}
      />
    </Stack>
  )
}

export function ScalarConstraintSection({
  localId,
  field,
  constraints,
  allFields,
  availableTypes,
  activeField,
  onPatch,
}: ConstraintEditorProps & {
  allFields: { field: Field }[]
  availableTypes?: TypeOption[]
  activeField?: Field
}) {
  if (field.kind === "slug")
    return (
      <SlugConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        allFields={allFields}
        onPatch={onPatch}
      />
    )

  if (
    field.kind === "text" ||
    field.kind === "textarea" ||
    field.kind === "email" ||
    field.kind === "password" ||
    field.kind === "markdown"
  )
    return (
      <TextConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
    )

  if (field.kind === "integer")
    return (
      <IntegerConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
    )

  if (
    field.kind === "bigint" ||
    field.kind === "float" ||
    field.kind === "decimal" ||
    field.kind === "money" ||
    field.kind === "measurement"
  )
    return (
      <DecimalConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
    )

  if (field.kind === "color")
    return (
      <ColorConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
    )

  if (field.kind === "computed")
    return (
      <ComputedConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
    )

  return (
    <StructuredConstraintSection
      localId={localId}
      field={field}
      constraints={constraints}
      allFields={allFields}
      availableTypes={availableTypes}
      activeField={activeField}
      onPatch={onPatch}
    />
  )
}

export function StructuredConstraintSection({
  localId,
  field,
  constraints,
  allFields,
  availableTypes,
  activeField,
  onPatch,
}: ConstraintEditorProps & {
  allFields: { field: Field }[]
  availableTypes?: TypeOption[]
  activeField?: Field
}) {
  if (field.kind === "date" || field.kind === "datetime")
    return (
      <DateConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        allFields={allFields}
        onPatch={onPatch}
      />
    )

  if (isChoiceKind(field.kind))
    return (
      <ChoiceConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        activeField={activeField}
        onPatch={onPatch}
      />
    )

  if (field.kind === "json")
    return (
      <JsonConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
    )

  if (field.kind === "relation")
    return (
      <RelationConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        availableTypes={availableTypes}
        locked={Boolean(activeField)}
        onPatch={onPatch}
      />
    )

  if (field.kind === "media")
    return (
      <MediaConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        locked={Boolean(activeField)}
        onPatch={onPatch}
      />
    )

  if (field.kind === "richtext")
    return (
      <RichTextConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
    )

  return null
}

export function NestedConstraintSection({
  localId,
  field,
  constraints,
  activeField,
  onUpdate,
  onPatch,
}: ConstraintEditorProps & {
  activeField?: Field
  onUpdate: (change: Partial<Field>) => void
}) {
  if (field.kind === "group" || field.kind === "repeater")
    return (
      <GroupRepeaterEditor
        localId={localId}
        field={field}
        constraints={constraints}
        activeField={activeField}
        onUpdate={onUpdate}
        onPatchConstraints={onPatch}
      />
    )

  if (field.kind === "flexible")
    return (
      <FlexibleLayoutsEditor
        localId={localId}
        field={field}
        constraints={constraints}
        activeField={activeField}
        onUpdate={onUpdate}
        onPatchConstraints={onPatch}
      />
    )

  return null
}

export function SlugConstraints({
  localId,
  field,
  constraints,
  allFields,
  onPatch,
}: ConstraintEditorProps & { allFields: { field: Field }[] }) {
  const changeSourceKey = useEventCallback((value: string | null) => {
    onPatch({
      sourceKey: value === null || value === "" ? undefined : value,
    })
  })

  const slugSources = allFields
    .map((entry) => entry.field)
    .filter(
      (item) => item.kind === "text" && item.key && item.key !== field.key,
    )

  return (
    <Stack>
      <Text tone="muted" size="small">
        Slugs must be unique for each locale in this post type.
      </Text>
      <TextConstraints
        localId={localId}
        field={field}
        constraints={constraints}
        onPatch={onPatch}
      />
      {slugSources.length > 0 && (
        <Stack>
          <Label htmlFor={`field-source-${localId}`}>Generate slug from</Label>
          <Select
            value={constraints.sourceKey ?? ""}
            onValueChange={changeSourceKey}
          >
            <SelectTrigger id={`field-source-${localId}`}>
              <SelectValue>
                {slugSources.find((item) => item.key === constraints.sourceKey)
                  ?.label ?? "Manual only"}
              </SelectValue>
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="">Manual only</SelectItem>
              {slugSources.map((item) => (
                <SelectItem key={item.key} value={item.key}>
                  {item.label || item.key}
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
        </Stack>
      )}
    </Stack>
  )
}

export function TextConstraints({
  localId,
  constraints,
  onPatch,
}: ConstraintEditorProps) {
  const changeMinLength = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ minLength: parseOptionalInt(event.target.value) })
    },
  )

  const changeMaxLength = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ maxLength: parseOptionalInt(event.target.value) })
    },
  )

  const changePattern = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ pattern: event.target.value || undefined })
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.grid)} />}>
      <Stack>
        <Label htmlFor={`field-minlen-${localId}`}>Min characters</Label>
        <Input
          id={`field-minlen-${localId}`}
          type="number"
          min={0}
          value={constraints.minLength ?? ""}
          onChange={changeMinLength}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-maxlen-${localId}`}>Max characters</Label>
        <Input
          id={`field-maxlen-${localId}`}
          type="number"
          min={1}
          value={constraints.maxLength ?? ""}
          onChange={changeMaxLength}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-pattern-${localId}`}>Pattern (regex)</Label>
        <Input
          id={`field-pattern-${localId}`}
          value={constraints.pattern ?? ""}
          placeholder="Optional regular expression"
          onChange={changePattern}
        />
      </Stack>
    </Box>
  )
}

export function IntegerConstraints({
  localId,
  constraints,
  onPatch,
}: ConstraintEditorProps) {
  const changeMin = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onPatch({ min: parseOptionalInt(event.target.value) })
  })

  const changeMax = useEventCallback((event: ChangeEvent<HTMLInputElement>) => {
    onPatch({ max: parseOptionalInt(event.target.value) })
  })

  const changeStep = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ step: parseOptionalInt(event.target.value) })
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.grid)} />}>
      <Stack>
        <Label htmlFor={`field-min-${localId}`}>Minimum</Label>
        <Input
          id={`field-min-${localId}`}
          type="number"
          value={constraints.min ?? ""}
          onChange={changeMin}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-max-${localId}`}>Maximum</Label>
        <Input
          id={`field-max-${localId}`}
          type="number"
          value={constraints.max ?? ""}
          onChange={changeMax}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-step-${localId}`}>Step</Label>
        <Input
          id={`field-step-${localId}`}
          type="number"
          min={1}
          value={constraints.step ?? ""}
          onChange={changeStep}
        />
      </Stack>
    </Box>
  )
}

export function DecimalConstraints({
  localId,
  field,
  constraints,
  onPatch,
}: ConstraintEditorProps) {
  const changeMinDecimal = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ minDecimal: event.target.value.trim() || undefined })
    },
  )

  const changeMaxDecimal = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ maxDecimal: event.target.value.trim() || undefined })
    },
  )

  const changeScale = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ scale: parseOptionalInt(event.target.value) })
    },
  )

  const changeCurrencies = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const codes = event.target.value
        .split(",")
        .map((code) => code.trim().toUpperCase())
        .filter(Boolean)

      onPatch({ currencies: codes.length > 0 ? codes : undefined })
    },
  )

  const changeUnits = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const units = event.target.value
        .split(",")
        .map((unit) => unit.trim())
        .filter(Boolean)

      onPatch({ units: units.length > 0 ? units : undefined })
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.grid)} />}>
      <Stack>
        <Label htmlFor={`field-mindec-${localId}`}>Minimum amount</Label>
        <Input
          id={`field-mindec-${localId}`}
          type="text"
          inputMode={field.kind === "bigint" ? "text" : "decimal"}
          value={constraints.minDecimal ?? ""}
          onChange={changeMinDecimal}
        />
      </Stack>
      <Stack>
        <Label htmlFor={`field-maxdec-${localId}`}>Maximum amount</Label>
        <Input
          id={`field-maxdec-${localId}`}
          type="text"
          inputMode={field.kind === "bigint" ? "text" : "decimal"}
          value={constraints.maxDecimal ?? ""}
          onChange={changeMaxDecimal}
        />
      </Stack>
      {field.kind !== "bigint" && field.kind !== "float" && (
        <Stack>
          <Label htmlFor={`field-scale-${localId}`}>Max decimal places</Label>
          <Input
            id={`field-scale-${localId}`}
            type="number"
            min={0}
            max={field.kind === "money" ? 6 : 18}
            value={constraints.scale ?? ""}
            onChange={changeScale}
          />
        </Stack>
      )}
      {field.kind === "money" && (
        <Stack>
          <Label htmlFor={`field-currencies-${localId}`}>
            Allowed currencies
          </Label>
          <Input
            id={`field-currencies-${localId}`}
            value={constraints.currencies?.join(", ") ?? ""}
            placeholder="USD, EUR, IDR (blank for any)"
            onChange={changeCurrencies}
          />
        </Stack>
      )}
      {field.kind === "measurement" && (
        <Stack>
          <Label htmlFor={`field-units-${localId}`}>Allowed units</Label>
          <Input
            id={`field-units-${localId}`}
            value={constraints.units?.join(", ") ?? ""}
            placeholder="m2, sqft, kg (blank for any)"
            onChange={changeUnits}
          />
        </Stack>
      )}
    </Box>
  )
}

export function ColorConstraints({
  localId,
  constraints,
  onPatch,
}: ConstraintEditorProps) {
  const changeAlpha = useEventCallback((allowAlpha: boolean) => {
    onPatch({ allowAlpha: allowAlpha || undefined })
  })

  const changePalette = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const colors = event.target.value
        .split(",")
        .map((item) => item.trim())
        .filter(Boolean)

      onPatch({ palette: colors.length > 0 ? colors : undefined })
    },
  )

  return (
    <Stack>
      <HStack>
        <Checkbox
          id={`color-alpha-${localId}`}
          checked={Boolean(constraints.allowAlpha)}
          onCheckedChange={changeAlpha}
        />
        <Label htmlFor={`color-alpha-${localId}`}>
          Allow alpha channel (#RRGGBBAA)
        </Label>
      </HStack>
      <Stack>
        <Label htmlFor={`color-palette-${localId}`}>Approved palette</Label>
        <Input
          id={`color-palette-${localId}`}
          value={constraints.palette?.join(", ") ?? ""}
          placeholder="#1d4ed8, #0f172a (blank for any hex)"
          onChange={changePalette}
        />
      </Stack>
    </Stack>
  )
}

export function ComputedConstraints({
  localId,
  constraints,
  onPatch,
}: ConstraintEditorProps) {
  const changeFormula = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onPatch({ formula: event.target.value.trim() || undefined })
    },
  )

  return (
    <Stack>
      <Label htmlFor={`computed-formula-${localId}`}>Formula</Label>
      <Input
        id={`computed-formula-${localId}`}
        value={constraints.formula ?? ""}
        placeholder="concat(first_name, last_name) or mul(price, quantity)"
        onChange={changeFormula}
      />
      <Text tone="muted" size="small">
        Approved operators: concat, add, sub, mul, lower, upper, slug.
      </Text>
    </Stack>
  )
}

const styles = stylex.create({
  grid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 10rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
})
