export type FieldKind = "text" | "textarea" | "boolean" | "integer"

export interface Field {
  id: string
  key: string
  label: string
  kind: FieldKind
  required: boolean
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

export type FieldValue = string | number | boolean | null

export interface Entry {
  id: string
  title: string
  status: "draft" | "in_trash"
  draftId: string
  values: Record<string, FieldValue>
}
