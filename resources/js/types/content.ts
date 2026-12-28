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
  | "date"
  | "time"
  | "datetime"
  | "select"
  | "multiselect"
  | "radio"
  | "checkbox_group"
  | "json"
  | "color"
  | "map"
  | "measurement"
  | "computed"
  | "relation"
  | "media"
  | "richtext"
  | "group"
  | "repeater"
  | "flexible"

export interface FieldOption {
  key: string
  label: string
}

export type ConditionOperator =
  | "equals"
  | "not_equals"
  | "empty"
  | "present"
  | "selected"

export interface FieldCondition {
  fieldKey: string
  operator: ConditionOperator
  value?: string
}

export interface FieldLayout {
  id: string
  key: string
  label: string
  fields: Field[]
}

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
  options?: FieldOption[]
  minItems?: number
  maxItems?: number
  minDate?: string
  maxDate?: string
  notBeforeField?: string
  jsonRoot?: "any" | "object" | "array"
  maxDepth?: number
  targetTypeKey?: string
  cardinality?: "one" | "many"
  mediaKinds?: ("image" | "file")[]
  editorPreset?: "compact" | "article" | "page"
  allowAlpha?: boolean
  palette?: string[]
  units?: string[]
  formula?: string
}

export interface Field {
  id: string
  key: string
  label: string
  kind: FieldKind
  required: boolean
  unique?: boolean
  localized?: boolean
  help?: string
  tab?: string
  constraints?: FieldConstraints
  conditions?: FieldCondition[]
  fields?: Field[]
  layouts?: FieldLayout[]
}

export interface PostType {
  id: string
  label: string
  plural: string
  key: string
  kind: "collection" | "singleton"
  locales?: string[]
  defaultLocale?: string
  candidateId: string
  activeId: string
  fields: Field[]
}

export interface MoneyValue {
  amount: string
  currency: string
}

export interface DateTimeValue {
  value: string
  timezone: string
}

export type JsonValue =
  | string
  | number
  | boolean
  | null
  | JsonValue[]
  | { [key: string]: JsonValue }

export type FieldValue = JsonValue

export interface Entry {
  id: string
  title: string
  status: "draft" | "in_trash"
  locale?: string
  availableLocales?: string[]
  draftId: string
  values: Record<string, FieldValue>
}

export interface EntryRevision {
  id: string
  parentId: string
  origin: string
  actor: string
  createdAt: string
  current: boolean
  values: Record<string, FieldValue>
}

export interface RelationOption {
  id: string
  title: string
}

export interface InverseReference {
  documentId: string
  typeId: string
  title: string
  typePlural: string
}

export interface TypeOption {
  key: string
  label: string
  plural: string
}

export interface SchemaChange {
  fieldKey: string
  change: string
  detail: string
}

export interface MigrationReport {
  hasPendingChanges: boolean
  compatible: boolean
  affectedEntries: number
  changes: SchemaChange[]
}

export interface RoleSummary {
  id: string
  key: string
  name: string
  designTypes: boolean
  activateTypes: boolean
  manageContent: boolean
  publishContent: boolean
  contentScope: "own" | "all"
  allowedTypes: string[]
  deniedFields: string[]
}

export interface MediaFolder {
  id: string
  name: string
  parentId: string
}

export interface MediaAsset {
  id: string
  folderId: string
  name: string
  filename: string
  mimeType: string
  sizeBytes: number
  sha256: string
  width: number
  height: number
  altText: string
  caption: string
  creator: string
  url: string
  isImage: boolean
  referenceCount?: number
}
