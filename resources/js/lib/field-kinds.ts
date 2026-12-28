import type { FieldKind } from "@/types/content"

export const fieldKinds: { value: FieldKind; label: string }[] = [
  { value: "text", label: "Short text" },
  { value: "textarea", label: "Long text" },
  { value: "slug", label: "Slug" },
  { value: "email", label: "Email" },
  { value: "url", label: "URL" },
  { value: "boolean", label: "Yes or no" },
  { value: "integer", label: "Whole number" },
  { value: "decimal", label: "Decimal" },
  { value: "money", label: "Money" },
  { value: "date", label: "Date" },
  { value: "time", label: "Time" },
  { value: "datetime", label: "Date and time" },
  { value: "select", label: "Select" },
  { value: "multiselect", label: "Multi-select" },
  { value: "radio", label: "Radio buttons" },
  { value: "checkbox_group", label: "Checkbox group" },
  { value: "json", label: "JSON" },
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
