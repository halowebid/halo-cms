import type { ChangeEvent } from "react"

import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type {
  DateTimeValue,
  Field,
  FieldValue,
  JsonValue,
  RelationOption,
} from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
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
import { Textarea } from "@/components/ui/textarea"
import { useEventCallback } from "@/hooks/use-event-callback"
import { commonTimezones } from "@/lib/field-kinds"
import { isNumber, isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

export interface StructuredInputProps {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  error?: string
  describedBy?: string
  relationOptions?: Record<string, RelationOption[]>
}

function readDateTimeValue(
  value: FieldValue | undefined,
): DateTimeValue | undefined {
  if (
    value instanceof Object &&
    !Array.isArray(value) &&
    isString(value.value) &&
    isString(value.timezone)
  ) {
    return { value: value.value, timezone: value.timezone }
  }

  return undefined
}

function scalarString(value: FieldValue | undefined): string {
  if (value == null || value instanceof Object) return ""

  return `${value}`
}

function selectedKeys(value: FieldValue | undefined): string[] {
  if (!Array.isArray(value)) return []

  const result: string[] = []

  for (const item of value) {
    if (isString(item)) result.push(item)
  }

  return result
}

function parseJsonText(
  source: string,
): { ok: true; value: JsonValue } | { ok: false } {
  try {
    const root: unknown = JSON.parse(source)
    const box: Record<string, JsonValue> = {}

    interface WorkItem {
      assign: (value: JsonValue) => void
      raw: unknown
    }

    const stack: WorkItem[] = [
      {
        assign(value) {
          box.root = value
        },
        raw: root,
      },
    ]

    while (stack.length > 0) {
      const item = stack.pop()

      if (!item) break

      const { assign, raw } = item

      if (
        raw === null ||
        raw === true ||
        raw === false ||
        isString(raw) ||
        isNumber(raw)
      ) {
        assign(raw)
      } else if (Array.isArray(raw)) {
        const list: JsonValue[] = Array.from({ length: raw.length }, () => null)
        assign(list)

        for (let i = 0; i < raw.length; i += 1) {
          const index = i

          stack.push({
            assign(value) {
              list[index] = value
            },
            raw: raw[index],
          })
        }
      } else if (raw instanceof Object) {
        const record: Record<string, JsonValue> = {}
        assign(record)

        for (const [key, value] of Object.entries(raw)) {
          stack.push({
            assign(next) {
              record[key] = next
            },
            raw: value,
          })
        }
      } else {
        assign(null)
      }
    }

    return { ok: true, value: box.root ?? null }
  } catch {
    return { ok: false }
  }
}

export function DateInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: StructuredInputProps) {
  const changeDate = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.(event.target.value)
    },
  )

  return (
    <Input
      id={controlId}
      type="date"
      min={field.constraints?.minDate}
      max={field.constraints?.maxDate}
      value={scalarString(value)}
      disabled={preview}
      aria-invalid={error ? true : undefined}
      aria-describedby={describedBy}
      onChange={changeDate}
    />
  )
}

export function TimeInput({
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: StructuredInputProps) {
  const changeTime = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.(event.target.value)
    },
  )

  return (
    <Input
      id={controlId}
      type="time"
      value={scalarString(value)}
      disabled={preview}
      aria-invalid={error ? true : undefined}
      aria-describedby={describedBy}
      onChange={changeTime}
    />
  )
}

export function DateTimeInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: StructuredInputProps) {
  const invalid = error ? true : undefined

  const dt = readDateTimeValue(value) ?? { value: "", timezone: "UTC" }

  const changeLocal = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.({ value: event.target.value, timezone: dt.timezone })
    },
  )

  const changeTimezone = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.({ value: dt.value, timezone: event.target.value })
    },
  )

  return (
    <Box render={<div {...stylex.props(styles.dateTimeGrid)} />}>
      <Input
        id={controlId}
        type="datetime-local"
        aria-label={`${field.label || "Date and time"} local value`}
        value={dt.value}
        disabled={preview}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        onChange={changeLocal}
      />
      <Box render={<div {...stylex.props(styles.timezoneBox)} />}>
        <Input
          id={`${controlId}-timezone`}
          type="text"
          list={`${controlId}-timezones`}
          placeholder="UTC"
          aria-label={`${field.label || "Date and time"} timezone`}
          value={dt.timezone}
          disabled={preview}
          aria-invalid={invalid}
          aria-describedby={describedBy}
          onChange={changeTimezone}
        />
        <datalist id={`${controlId}-timezones`}>
          {commonTimezones.map((tz) => (
            <option key={tz} value={tz}>
              {tz}
            </option>
          ))}
        </datalist>
      </Box>
    </Box>
  )
}

export function SelectFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: StructuredInputProps) {
  const options = field.constraints?.options ?? []
  const current = scalarString(value)

  const changeSelect = useEventCallback((next: string | null) => {
    onChange?.(next === null || next === "" ? null : next)
  })

  const currentLabel =
    options.find((opt) => opt.key === current)?.label ?? "Choose an option"

  return (
    <Select value={current} disabled={preview} onValueChange={changeSelect}>
      <SelectTrigger
        id={controlId}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
      >
        <SelectValue>{currentLabel}</SelectValue>
      </SelectTrigger>
      <SelectPopup>
        {!field.required && <SelectItem value="">None</SelectItem>}
        {options.map((opt) => (
          <SelectItem key={opt.key} value={opt.key}>
            {opt.label}
          </SelectItem>
        ))}
      </SelectPopup>
    </Select>
  )
}

export function RadioGroupInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: StructuredInputProps) {
  const options = field.constraints?.options ?? []
  const current = scalarString(value)

  const changeRadio = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.(event.target.value)
    },
  )

  return (
    <Box
      render={
        <fieldset
          id={controlId}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          {...stylex.props(styles.group)}
        />
      }
    >
      <legend {...stylex.props(styles.srOnly)}>
        {field.label || "Choices"}
      </legend>
      <Stack>
        {options.map((opt) => {
          const itemId = `${controlId}-${opt.key}`

          return (
            <HStack key={opt.key}>
              <input
                id={itemId}
                type="radio"
                form=""
                name={controlId}
                value={opt.key}
                checked={current === opt.key}
                disabled={preview}
                onChange={changeRadio}
              />
              <Label htmlFor={itemId}>{opt.label}</Label>
            </HStack>
          )
        })}
      </Stack>
    </Box>
  )
}

export function MultiChoiceInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: StructuredInputProps) {
  const options = field.constraints?.options ?? []
  const selected = selectedKeys(value)
  const selectedSet = new Set(selected)

  const toggleOption = useEventCallback(
    (optionKey: string, checked: boolean) => {
      const next = checked
        ? selectedSet.has(optionKey)
          ? selected
          : [...selected, optionKey]
        : selected.filter((item) => item !== optionKey)

      onChange?.(next)
    },
  )

  return (
    <Box
      render={
        <fieldset
          id={controlId}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          {...stylex.props(styles.group)}
        />
      }
    >
      <legend {...stylex.props(styles.srOnly)}>
        {field.label || "Choices"}
      </legend>
      <Stack>
        {options.map((opt) => (
          <MultiChoiceRow
            key={opt.key}
            controlId={`${controlId}-${opt.key}`}
            optionKey={opt.key}
            label={opt.label}
            checked={selectedSet.has(opt.key)}
            disabled={preview}
            onToggle={toggleOption}
          />
        ))}
      </Stack>
    </Box>
  )
}

export function MultiChoiceRow({
  controlId,
  optionKey,
  label,
  checked,
  disabled,
  onToggle,
}: {
  controlId: string
  optionKey: string
  label: string
  checked: boolean
  disabled?: boolean
  onToggle: (optionKey: string, checked: boolean) => void
}) {
  const changeChecked = useEventCallback((next: boolean) => {
    onToggle(optionKey, next)
  })

  return (
    <HStack>
      <Checkbox
        id={controlId}
        checked={checked}
        disabled={disabled}
        onCheckedChange={changeChecked}
      />
      <Label htmlFor={controlId}>{label}</Label>
    </HStack>
  )
}

export function JsonFieldInput({
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: StructuredInputProps) {
  const [text, setText] = useState(() =>
    value === undefined || value === null ? "" : JSON.stringify(value, null, 2),
  )

  const [syntaxError, setSyntaxError] = useState<string | undefined>()

  const changeJson = useEventCallback(
    (event: ChangeEvent<HTMLTextAreaElement>) => {
      const next = event.target.value
      setText(next)

      if (next.trim() === "") {
        setSyntaxError(undefined)
        onChange?.(null)

        return
      }

      const parsed = parseJsonText(next)

      if (parsed.ok) {
        setSyntaxError(undefined)
        onChange?.(parsed.value)
      }
    },
  )

  const validateOnBlur = useEventCallback(() => {
    if (text.trim() === "") {
      setSyntaxError(undefined)

      return
    }

    const parsed = parseJsonText(text)

    if (parsed.ok) {
      setSyntaxError(undefined)
      onChange?.(parsed.value)
    } else {
      setSyntaxError("Enter valid JSON.")
    }
  })

  const invalid = error || syntaxError ? true : undefined

  return (
    <Stack>
      <Textarea
        id={controlId}
        value={text}
        placeholder="{}"
        disabled={preview}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        onChange={changeJson}
        onBlur={validateOnBlur}
      />
      {!error && syntaxError && (
        <Text role="alert" tone="destructive">
          {syntaxError}
        </Text>
      )}
    </Stack>
  )
}

const emptyRelations: RelationOption[] = []

function optionTitle(title: string | undefined, fallback: string): string {
  return title && title.length > 0 ? title : fallback
}

export function RelationFieldInput(props: StructuredInputProps) {
  const { field, relationOptions } = props
  const options = relationOptions?.[field.id] ?? emptyRelations

  if (field.constraints?.cardinality === "many") {
    return (
      <ManyRelationInput
        field={field}
        value={props.value}
        options={options}
        preview={props.preview}
        controlId={props.controlId}
        error={props.error}
        describedBy={props.describedBy}
        onChange={props.onChange}
      />
    )
  }

  return (
    <SingleRelationInput
      field={field}
      value={props.value}
      options={options}
      preview={props.preview}
      controlId={props.controlId}
      error={props.error}
      describedBy={props.describedBy}
      onChange={props.onChange}
    />
  )
}

export function SingleRelationInput({
  field,
  value,
  options,
  preview,
  controlId,
  error,
  describedBy,
  onChange,
}: {
  field: Field
  value: FieldValue | undefined
  options: RelationOption[]
  preview?: boolean
  controlId?: string
  error?: string
  describedBy?: string
  onChange?: (value: FieldValue) => void
}) {
  const current = scalarString(value)

  const changeSingle = useEventCallback((next: string | null) => {
    onChange?.(next === null || next === "" ? null : next)
  })

  const matched = options.find((opt) => opt.id === current)

  const currentLabel = optionTitle(
    matched?.title,
    current ? "Selected entry" : "Choose a related entry",
  )

  return (
    <Select
      value={current}
      disabled={Boolean(preview) || options.length === 0}
      onValueChange={changeSingle}
    >
      <SelectTrigger
        id={controlId}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
      >
        <SelectValue>
          {options.length === 0 ? "No related entries available" : currentLabel}
        </SelectValue>
      </SelectTrigger>
      <SelectPopup>
        {!field.required && <SelectItem value="">None</SelectItem>}
        {options.map((opt) => (
          <SelectItem key={opt.id} value={opt.id}>
            {optionTitle(opt.title, "Untitled")}
          </SelectItem>
        ))}
      </SelectPopup>
    </Select>
  )
}

export function ManyRelationInput({
  field,
  value,
  options,
  preview,
  controlId,
  error,
  describedBy,
  onChange,
}: {
  field: Field
  value: FieldValue | undefined
  options: RelationOption[]
  preview?: boolean
  controlId?: string
  error?: string
  describedBy?: string
  onChange?: (value: FieldValue) => void
}) {
  const selected = selectedKeys(value)
  const selectedSet = new Set(selected)
  const optionById = new Map(options.map((opt) => [opt.id, opt]))
  const remaining = options.filter((opt) => !selectedSet.has(opt.id))

  const addItem = useEventCallback((id: string | null) => {
    if (id && !selectedSet.has(id)) onChange?.([...selected, id])
  })

  const moveItem = useEventCallback((index: number, delta: number) => {
    const target = index + delta

    if (target < 0 || target >= selected.length) return

    const next = [...selected]
    const item = next[index]
    next.splice(index, 1)
    next.splice(target, 0, item)
    onChange?.(next)
  })

  const removeItem = useEventCallback((id: string) => {
    onChange?.(selected.filter((item) => item !== id))
  })

  return (
    <Stack>
      {selected.length === 0 && (
        <Text tone="muted" size="small">
          No related {field.label || "entries"} selected.
        </Text>
      )}
      {selected.map((id, index) => (
        <ManyRelationRow
          key={id}
          id={id}
          title={optionTitle(optionById.get(id)?.title, "Untitled")}
          index={index}
          count={selected.length}
          preview={preview}
          onMove={moveItem}
          onRemove={removeItem}
        />
      ))}
      {!preview && remaining.length > 0 && (
        <Select value="" onValueChange={addItem}>
          <SelectTrigger
            id={controlId}
            aria-invalid={error ? true : undefined}
            aria-describedby={describedBy}
          >
            <SelectValue>Add related entry</SelectValue>
          </SelectTrigger>
          <SelectPopup>
            {remaining.map((opt) => (
              <SelectItem key={opt.id} value={opt.id}>
                {optionTitle(opt.title, "Untitled")}
              </SelectItem>
            ))}
          </SelectPopup>
        </Select>
      )}
    </Stack>
  )
}

export function ManyRelationRow({
  id,
  title,
  index,
  count,
  preview,
  onMove,
  onRemove,
}: {
  id: string
  title: string
  index: number
  count: number
  preview?: boolean
  onMove: (index: number, delta: number) => void
  onRemove: (id: string) => void
}) {
  const moveUp = useEventCallback(() => onMove(index, -1))
  const moveDown = useEventCallback(() => onMove(index, 1))
  const remove = useEventCallback(() => onRemove(id))

  return (
    <Box render={<div {...stylex.props(styles.relationRow)} />}>
      <Text variant="label">{title}</Text>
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
  )
}

const styles = stylex.create({
  dateTimeGrid: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) minmax(8rem, 13rem)",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "center",
  },
  timezoneBox: {
    minInlineSize: 0,
  },
  group: {
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
    margin: 0,
  },
  srOnly: {
    position: "absolute",
    inlineSize: "1px",
    blockSize: "1px",
    overflow: "hidden",
    clipPath: "inset(50%)",
    whiteSpace: "nowrap",
  },
  relationRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 2)`,
  },
})
