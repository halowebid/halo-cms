import type { ChangeEvent, ComponentType } from "react"

import * as stylex from "@stylexjs/stylex"

import type {
  Field,
  FieldKind,
  FieldValue,
  MediaAsset,
  MoneyValue,
  RelationOption,
} from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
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
import { commonCurrencies, slugify } from "@/lib/field-kinds"
import { isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

import {
  ColorFieldInput,
  ComputedFieldInput,
  MapFieldInput,
  MeasurementFieldInput,
} from "./extra-inputs"
import { RichTextFieldInput } from "./lexical-editor"
import { MarkdownPreview, MarkdownSource } from "./markdown-input"
import { MediaFieldInput } from "./media-input"
import {
  FlexibleFieldInput,
  GroupFieldInput,
  RepeaterFieldInput,
} from "./nested-inputs"
import {
  DateInput,
  DateTimeInput,
  JsonFieldInput,
  MultiChoiceInput,
  RadioGroupInput,
  RelationFieldInput,
  SelectFieldInput,
  TimeInput,
} from "./structured-inputs"

interface Props {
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
  sourceValue?: string
}

function readMoneyValue(value: FieldValue | undefined): MoneyValue | undefined {
  if (
    value instanceof Object &&
    !Array.isArray(value) &&
    isString(value.amount) &&
    isString(value.currency)
  ) {
    return { amount: value.amount, currency: value.currency }
  }

  return undefined
}

function textValue(value: FieldValue | undefined): string {
  if (value == null || value instanceof Object) return ""

  return `${value}`
}

export function FieldControl({
  field,
  value,
  onChange,
  preview = false,
  controlId,
  error,
  allErrors,
  errorPath,
  relationOptions,
  mediaAssets,
  sourceValue,
}: Props) {
  const id = controlId ?? `field-${field.id}`
  const helpId = field.help ? `${id}-help` : undefined
  const errorId = error ? `${id}-error` : undefined

  const describedBy = [helpId, errorId].filter(Boolean).join(" ") || undefined

  return (
    <Stack>
      <Label htmlFor={id}>
        {field.label || "Untitled field"}
        {field.required ? " (required)" : ""}
      </Label>
      {field.help && (
        <Text id={helpId} tone="muted" size="small">
          {field.help}
        </Text>
      )}
      <FieldInput
        field={field}
        value={value}
        onChange={onChange}
        preview={preview}
        controlId={id}
        error={error}
        allErrors={allErrors}
        errorPath={errorPath ?? field.key}
        relationOptions={relationOptions}
        mediaAssets={mediaAssets}
        describedBy={describedBy}
        sourceValue={sourceValue}
      />
      {error && (
        <Text id={errorId} role="alert" tone="destructive">
          {error}
        </Text>
      )}
    </Stack>
  )
}

interface InputProps extends Props {
  describedBy?: string
}

export function FieldInput(props: InputProps) {
  const Component = inputByKind[props.field.kind]

  return <Component {...props} />
}

export function BooleanInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: InputProps) {
  const changeBoolean = useEventCallback((checked: boolean) => {
    onChange?.(checked)
  })

  const changeOptional = useEventCallback((choice: string | null) => {
    onChange?.(choice === "Yes" ? true : choice === "No" ? false : null)
  })

  if (!field.required)
    return (
      <Select
        disabled={preview}
        value={value === true ? "Yes" : value === false ? "No" : "Not set"}
        onValueChange={changeOptional}
      >
        <SelectTrigger
          id={controlId}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectPopup>
          <SelectItem value="Not set">Not set</SelectItem>
          <SelectItem value="Yes">Yes</SelectItem>
          <SelectItem value="No">No</SelectItem>
        </SelectPopup>
      </Select>
    )

  return (
    <Checkbox
      id={controlId}
      checked={value === true}
      disabled={preview}
      aria-invalid={error ? true : undefined}
      aria-describedby={describedBy}
      onCheckedChange={changeBoolean}
    />
  )
}

export function TextareaInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: InputProps) {
  const changeText = useEventCallback(
    (event: ChangeEvent<HTMLTextAreaElement>) => {
      onChange?.(event.target.value)
    },
  )

  return (
    <Textarea
      id={controlId}
      value={textValue(value)}
      minLength={field.constraints?.minLength}
      maxLength={field.constraints?.maxLength}
      disabled={preview}
      aria-invalid={error ? true : undefined}
      aria-describedby={describedBy}
      onChange={changeText}
    />
  )
}

export function MarkdownInput(props: InputProps) {
  return (
    <Stack>
      <MarkdownSource
        id={props.controlId}
        value={textValue(props.value)}
        onChange={props.onChange}
        disabled={props.preview}
        minLength={props.field.constraints?.minLength}
        maxLength={props.field.constraints?.maxLength}
        error={props.error}
        describedBy={props.describedBy}
      />
      <MarkdownPreview source={textValue(props.value)} />
    </Stack>
  )
}

export function MoneyInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: InputProps) {
  const invalid = error ? true : undefined

  const money = readMoneyValue(value) ?? {
    amount: "",
    currency: field.constraints?.currencies?.[0] ?? "USD",
  }

  const changeAmount = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.({ amount: event.target.value, currency: money.currency })
    },
  )

  const changeCurrency = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.({
        amount: money.amount,
        currency: event.target.value.toUpperCase().slice(0, 3),
      })
    },
  )

  const selectCurrency = useEventCallback((next: string | null) => {
    if (next !== null) onChange?.({ amount: money.amount, currency: next })
  })

  const currencies = field.constraints?.currencies
  const hasRestricted = Boolean(currencies && currencies.length > 0)

  return (
    <Box render={<div {...stylex.props(styles.pair)} />}>
      <Input
        id={controlId}
        type="text"
        inputMode="decimal"
        placeholder="0.00"
        aria-label={`${field.label || "Money"} amount`}
        value={money.amount}
        disabled={preview}
        aria-invalid={invalid}
        aria-describedby={describedBy}
        onChange={changeAmount}
      />
      {hasRestricted && currencies ? (
        <Select
          value={money.currency}
          disabled={preview}
          onValueChange={selectCurrency}
        >
          <SelectTrigger
            id={`${controlId}-currency`}
            aria-label={`${field.label || "Money"} currency`}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectPopup>
            {currencies.map((code) => (
              <SelectItem key={code} value={code}>
                {code}
              </SelectItem>
            ))}
          </SelectPopup>
        </Select>
      ) : (
        <Box render={<div {...stylex.props(styles.currencyBox)} />}>
          <Input
            id={`${controlId}-currency`}
            type="text"
            maxLength={3}
            list={`${controlId}-currencies`}
            placeholder="USD"
            aria-label={`${field.label || "Money"} currency`}
            value={money.currency}
            disabled={preview}
            aria-invalid={invalid}
            aria-describedby={describedBy}
            onChange={changeCurrency}
          />
          <datalist id={`${controlId}-currencies`}>
            {commonCurrencies.map((code) => (
              <option key={code} value={code}>
                {code}
              </option>
            ))}
          </datalist>
        </Box>
      )}
    </Box>
  )
}

export function SlugInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
  sourceValue,
}: InputProps) {
  const changeSlug = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onChange?.(event.target.value)
    },
  )

  const generateSlug = useEventCallback(() => {
    if (sourceValue) onChange?.(slugify(sourceValue))
  })

  return (
    <Box render={<div {...stylex.props(styles.pair)} />}>
      <Input
        id={controlId}
        type="text"
        placeholder="my-entry-slug"
        value={textValue(value)}
        minLength={field.constraints?.minLength}
        maxLength={field.constraints?.maxLength}
        disabled={preview}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        onChange={changeSlug}
      />
      {!preview && sourceValue && (
        <Button variant="outline" onClick={generateSlug}>
          Generate
        </Button>
      )}
    </Box>
  )
}

function inputTypeFor(kind: Field["kind"]) {
  if (kind === "integer" || kind === "decimal" || kind === "float")
    return "number"

  if (kind === "password") return "password"

  if (kind === "email") return "email"

  if (kind === "url") return "url"

  return "text"
}

export function ScalarTextInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  error,
  describedBy,
}: InputProps) {
  const changeValue = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      if (field.kind === "integer" || field.kind === "float") {
        onChange?.(
          event.target.value === "" ? null : Number(event.target.value),
        )
      } else {
        onChange?.(event.target.value)
      }
    },
  )

  const isInt = field.kind === "integer"
  const fractional = field.kind === "decimal" || field.kind === "float"

  const isText =
    field.kind === "text" || field.kind === "email" || field.kind === "password"

  return (
    <Input
      id={controlId}
      type={inputTypeFor(field.kind)}
      autoComplete={field.kind === "password" ? "new-password" : undefined}
      inputMode={fractional ? "decimal" : undefined}
      step={
        fractional ? 0.01 : isInt ? (field.constraints?.step ?? 1) : undefined
      }
      min={isInt ? field.constraints?.min : undefined}
      max={isInt ? field.constraints?.max : undefined}
      minLength={isText ? field.constraints?.minLength : undefined}
      maxLength={isText ? field.constraints?.maxLength : undefined}
      value={field.kind === "password" ? undefined : textValue(value)}
      disabled={preview}
      aria-invalid={error ? true : undefined}
      aria-describedby={describedBy}
      onChange={changeValue}
    />
  )
}

export function GroupInputAdapter(props: InputProps) {
  return <GroupFieldInput {...props} ChildControl={FieldControl} />
}

export function RepeaterInputAdapter(props: InputProps) {
  return <RepeaterFieldInput {...props} ChildControl={FieldControl} />
}

export function FlexibleInputAdapter(props: InputProps) {
  return <FlexibleFieldInput {...props} ChildControl={FieldControl} />
}

const inputByKind: Record<FieldKind, ComponentType<InputProps>> = {
  text: ScalarTextInput,
  textarea: TextareaInput,
  markdown: MarkdownInput,
  slug: SlugInput,
  email: ScalarTextInput,
  password: ScalarTextInput,
  url: ScalarTextInput,
  boolean: BooleanInput,
  integer: ScalarTextInput,
  bigint: ScalarTextInput,
  decimal: ScalarTextInput,
  float: ScalarTextInput,
  money: MoneyInput,
  date: DateInput,
  time: TimeInput,
  datetime: DateTimeInput,
  select: SelectFieldInput,
  multiselect: MultiChoiceInput,
  radio: RadioGroupInput,
  checkbox_group: MultiChoiceInput,
  json: JsonFieldInput,
  color: ColorFieldInput,
  map: MapFieldInput,
  measurement: MeasurementFieldInput,
  computed: ComputedFieldInput,
  relation: RelationFieldInput,
  media: MediaFieldInput,
  richtext: RichTextFieldInput,
  group: GroupInputAdapter,
  repeater: RepeaterInputAdapter,
  flexible: FlexibleInputAdapter,
}

const styles = stylex.create({
  pair: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "center",
  },
  currencyBox: {
    inlineSize: "6rem",
  },
})
