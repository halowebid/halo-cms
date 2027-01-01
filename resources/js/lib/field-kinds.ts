import type {
  Field,
  FieldCondition,
  FieldKind,
  FieldValue,
} from "@/types/content"

import { isNumber, isString } from "@/lib/stylex"

export const fieldKinds: { value: FieldKind; label: string }[] = [
  { value: "text", label: "Short text" },
  { value: "textarea", label: "Long text" },
  { value: "markdown", label: "Markdown" },
  { value: "slug", label: "Slug" },
  { value: "email", label: "Email" },
  { value: "password", label: "Password" },
  { value: "url", label: "URL" },
  { value: "boolean", label: "Yes or no" },
  { value: "integer", label: "Whole number" },
  { value: "bigint", label: "Big integer" },
  { value: "decimal", label: "Decimal" },
  { value: "float", label: "Float" },
  { value: "money", label: "Money" },
  { value: "date", label: "Date" },
  { value: "time", label: "Time" },
  { value: "datetime", label: "Date and time" },
  { value: "select", label: "Select" },
  { value: "multiselect", label: "Multi-select" },
  { value: "radio", label: "Radio buttons" },
  { value: "checkbox_group", label: "Checkbox group" },
  { value: "json", label: "JSON" },
  { value: "color", label: "Color" },
  { value: "map", label: "Map coordinates" },
  { value: "measurement", label: "Measurement" },
  { value: "computed", label: "Computed (read-only)" },
  { value: "relation", label: "Relation" },
  { value: "media", label: "Media asset" },
  { value: "richtext", label: "Rich text" },
  { value: "group", label: "Field group" },
  { value: "repeater", label: "Repeater" },
  { value: "flexible", label: "Flexible layout" },
]

export const commonCurrencies = [
  "USD",
  "EUR",
  "GBP",
  "IDR",
  "SGD",
  "AUD",
  "CAD",
  "JPY",
]

export const commonTimezones = [
  "UTC",
  "America/New_York",
  "America/Chicago",
  "America/Denver",
  "America/Los_Angeles",
  "Europe/London",
  "Europe/Paris",
  "Europe/Berlin",
  "Asia/Jakarta",
  "Asia/Singapore",
  "Asia/Tokyo",
  "Australia/Sydney",
]

export function isChoiceKind(kind: FieldKind): boolean {
  return (
    kind === "select" ||
    kind === "multiselect" ||
    kind === "radio" ||
    kind === "checkbox_group"
  )
}

export function isMultiChoiceKind(kind: FieldKind): boolean {
  return kind === "multiselect" || kind === "checkbox_group"
}

export function fieldKindLabel(kind: FieldKind): string {
  return fieldKinds.find((item) => item.value === kind)?.label ?? kind
}

export function supportsUnique(kind: FieldKind): boolean {
  return (
    kind === "text" ||
    kind === "slug" ||
    kind === "email" ||
    kind === "url" ||
    kind === "integer" ||
    kind === "decimal"
  )
}

export function slugify(value: string): string {
  return value
    .toLowerCase()
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 200)
}

export function isContainerKind(kind: FieldKind): boolean {
  return kind === "group" || kind === "repeater" || kind === "flexible"
}

function scalarConditionValue(
  target: Field,
  value: FieldValue | undefined,
): string {
  if (value === undefined || value === null) return ""

  if (target.kind === "boolean") return value === true ? "true" : "false"

  if (isNumber(value)) return `${value}`

  if (isString(value)) return value

  if (value instanceof Object && !Array.isArray(value)) {
    if (target.kind === "money" && isString(value.amount)) return value.amount

    if (target.kind === "datetime" && isString(value.value)) return value.value
  }

  return ""
}

function isEmptyForCondition(
  target: Field,
  value: FieldValue | undefined,
): boolean {
  if (value === undefined || value === null) return true

  if (target.kind === "boolean") return value !== true

  if (isString(value)) return value.trim() === ""

  if (Array.isArray(value)) return value.length === 0

  if (value instanceof Object) return Object.keys(value).length === 0

  return false
}

function matchesCondition(
  target: Field,
  value: FieldValue | undefined,
  cond: FieldCondition,
): boolean {
  const expected = cond.value ?? ""

  switch (cond.operator) {
    case "empty":
      return isEmptyForCondition(target, value)
    case "present":
      return !isEmptyForCondition(target, value)
    case "equals":
      return scalarConditionValue(target, value) === expected
    case "not_equals":
      return scalarConditionValue(target, value) !== expected
    case "selected":
      if (Array.isArray(value)) {
        return value.some((item) => isString(item) && item === expected)
      }

      return scalarConditionValue(target, value) === expected
  }
}

export function isFieldVisible(
  field: Field,
  siblings: Field[],
  values: Record<string, FieldValue>,
): boolean {
  if (!field.conditions || field.conditions.length === 0) return true

  const byKey = new Map(siblings.map((item) => [item.key, item]))

  for (const cond of field.conditions) {
    const target = byKey.get(cond.fieldKey)

    if (!target) return false

    if (!matchesCondition(target, values[target.id], cond)) return false
  }

  return true
}
