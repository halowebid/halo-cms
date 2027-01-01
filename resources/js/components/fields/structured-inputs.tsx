import type { ChangeEvent } from "react"

import * as stylex from "@stylexjs/stylex"
import { ArrowDownIcon, ArrowUpIcon, PlusIcon, XIcon } from "lucide-react"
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
              Object.defineProperty(record, key, {
                value: next,
                enumerable: true,
                writable: true,
                configurable: true,
              })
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
      event.currentTarget.setCustomValidity("")

      if (next.trim() === "") {
        setSyntaxError(undefined)
        onChange?.(null)

        return
      }

      const parsed = parseJsonText(next)

      if (parsed.ok) {
        setSyntaxError(undefined)
        onChange?.(parsed.value)
      } else {
        event.currentTarget.setCustomValidity("Enter valid JSON.")
      }
    },
  )

  const validateOnBlur = useEventCallback(
    (event: ChangeEvent<HTMLTextAreaElement>) => {
      setSyntaxError(event.currentTarget.validationMessage || undefined)
    },
  )

  const invalid = error || syntaxError ? true : undefined

  return (
    <Stack>
      <Textarea
        id={controlId}
        value={text}
        data-json-field=""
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

export function RelationFieldInput({
  field,
  value,
  relationOptions,
  preview,
  controlId,
  error,
  describedBy,
  onChange,
}: StructuredInputProps) {
  const [search, setSearch] = useState("")
  const options = relationOptions?.[field.id] ?? emptyRelations
  const many = field.constraints?.cardinality === "many"
  const current = scalarString(value)
  const selected = many ? selectedKeys(value) : current ? [current] : []
  const selectedSet = new Set(selected)
  const optionById = new Map(options.map((option) => [option.id, option]))
  const query = search.trim().toLocaleLowerCase()

  const remaining = options.filter(
    (option) =>
      !selectedSet.has(option.id) &&
      optionTitle(option.title, "Untitled").toLocaleLowerCase().includes(query),
  )

  const removeItem = useEventCallback((id: string) => {
    onChange?.(many ? selected.filter((item) => item !== id) : null)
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

  const changeSearch = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setSearch(event.target.value)
    },
  )

  const selectItem = useEventCallback((id: string) => {
    onChange?.(many ? [...selected, id] : id)
    setSearch("")
  })

  return (
    <Stack>
      {selected.length > 0 && (
        <Box
          render={
            <ul
              aria-label={`Selected ${field.label || "entries"}`}
              {...stylex.props(styles.relationList)}
            />
          }
        >
          {selected.map((id, index) => (
            <RelationSelectedRow
              key={id}
              id={id}
              title={optionTitle(optionById.get(id)?.title, "Selected entry")}
              index={index}
              count={selected.length}
              many={many}
              preview={preview}
              onMove={moveItem}
              onRemove={removeItem}
            />
          ))}
        </Box>
      )}
      <Input
        id={controlId}
        type="search"
        value={search}
        placeholder={`Search ${field.label.toLocaleLowerCase()}`}
        disabled={Boolean(preview) || options.length === 0}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        onChange={changeSearch}
      />
      {options.length === 0 ? (
        <Text tone="muted" size="small">
          No related entries available.
        </Text>
      ) : remaining.length === 0 ? (
        <Text tone="muted" size="small">
          {query ? "No matching entries." : "No more entries to select."}
        </Text>
      ) : (
        <Box
          render={
            <ul
              aria-label={`Available ${field.label || "entries"}`}
              {...stylex.props(styles.relationOptions)}
            />
          }
        >
          {remaining.map((option) => (
            <RelationOptionRow
              key={option.id}
              option={option}
              preview={preview}
              onSelect={selectItem}
            />
          ))}
        </Box>
      )}
    </Stack>
  )
}

export function RelationSelectedRow({
  id,
  title,
  index,
  count,
  many,
  preview,
  onMove,
  onRemove,
}: {
  id: string
  title: string
  index: number
  count: number
  many: boolean
  preview?: boolean
  onMove: (index: number, delta: number) => void
  onRemove: (id: string) => void
}) {
  const moveUp = useEventCallback(() => onMove(index, -1))
  const moveDown = useEventCallback(() => onMove(index, 1))
  const remove = useEventCallback(() => onRemove(id))

  return (
    <Box render={<li {...stylex.props(styles.relationRow)} />}>
      <Box render={<div {...stylex.props(styles.relationTitle)} />}>
        <Text variant="label">{title}</Text>
      </Box>
      <HStack>
        {many && count > 1 && (
          <>
            <Button
              size="icon-xs"
              variant="ghost"
              aria-label={`Move ${title} up`}
              disabled={Boolean(preview) || index === 0}
              onClick={moveUp}
            >
              <ArrowUpIcon aria-hidden="true" size={14} />
            </Button>
            <Button
              size="icon-xs"
              variant="ghost"
              aria-label={`Move ${title} down`}
              disabled={Boolean(preview) || index === count - 1}
              onClick={moveDown}
            >
              <ArrowDownIcon aria-hidden="true" size={14} />
            </Button>
          </>
        )}
        <Button
          size="icon-xs"
          variant="ghost"
          aria-label={`Remove ${title}`}
          disabled={preview}
          onClick={remove}
        >
          <XIcon aria-hidden="true" size={14} />
        </Button>
      </HStack>
    </Box>
  )
}

export function RelationOptionRow({
  option,
  preview,
  onSelect,
}: {
  option: RelationOption
  preview?: boolean
  onSelect: (id: string) => void
}) {
  const select = useEventCallback(() => onSelect(option.id))

  return (
    <Box render={<li />}>
      <Button variant="outline" size="sm" disabled={preview} onClick={select}>
        <PlusIcon size={14} aria-hidden />
        <Box render={<span {...stylex.props(styles.relationOptionTitle)} />}>
          {optionTitle(option.title, "Untitled")}
        </Box>
      </Button>
    </Box>
  )
}

const styles = stylex.create({
  dateTimeGrid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 15rem), 1fr))",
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
  relationList: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 1)`,
    listStyle: "none",
    margin: 0,
    padding: 0,
  },
  relationOptions: {
    display: "flex",
    flexWrap: "wrap",
    gap: "0.5rem",
    listStyle: "none",
    margin: 0,
    padding: 0,
    maxBlockSize: "12rem",
    overflowY: "auto",
  },
  relationOptionTitle: {
    maxInlineSize: "min(18rem, 48vw)",
    overflow: "hidden",
    textOverflow: "ellipsis",
    textAlign: "start",
  },
  relationTitle: {
    minInlineSize: 0,
    overflowWrap: "anywhere",
    flex: "1 1 5rem",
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
