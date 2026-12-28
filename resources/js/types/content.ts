export type FieldKind =
  | "text"
  | "textarea"
  | "slug"
  | "email"
  | "url"
  | "boolean"
  | "integer"
  | "decimal"
  | "money"

export interface FieldConstraints {
  minLength?: number
  maxLength?: number
  pattern?: string
  min?: number
  max?: number
  step?: number
  minDecimal?: string
  maxDecimal?: string
  scale?: number
  currencies?: string[]
  allowedSchemes?: string[]
  sourceKey?: string
}

export interface Field {
  id: string
  key: string
  label: string
  kind: FieldKind
  required: boolean
  unique?: boolean
  help?: string
  constraints?: FieldConstraints
}

export interface PostType {
  id: string
  label: string
  plural: string
  key: string
  kind: "collection" | "singleton"
  candidateId: string
  activeId: string
  fields: Field[]
}

export interface MoneyValue {
  amount: string
  currency: string
}

export type FieldValue = string | number | boolean | MoneyValue | null

export interface Entry {
  id: string
  title: string
  status: "draft" | "in_trash"
  draftId: string
  values: Record<string, FieldValue>
}
