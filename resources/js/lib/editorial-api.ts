import type {
  FieldValue,
  RenderedDocument,
  RenderedField,
  RevisionDiff,
  RevisionFieldDiff,
  RevisionRowDiff,
} from "@/types/content"

import { isNumber, isString } from "@/lib/stylex"

function toFieldValue(text: string): FieldValue {
  try {
    const parsed: unknown = JSON.parse(text)

    if (
      parsed === null ||
      isString(parsed) ||
      isNumber(parsed) ||
      parsed === true ||
      parsed === false
    ) {
      return parsed
    }

    if (Array.isArray(parsed)) {
      return parsed.map((item) => toFieldValue(JSON.stringify(item)))
    }

    if (parsed instanceof Object) {
      const out: Record<string, FieldValue> = {}

      for (const [k, v] of Object.entries(parsed)) {
        out[k] = toFieldValue(JSON.stringify(v))
      }

      return out
    }
  } catch {
    return null
  }

  return null
}

function parseRenderedFieldJSON(text: string): RenderedField | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    let key = ""
    let label = ""
    let kind = ""
    let html = ""
    let value: FieldValue = null

    for (const [k, raw] of Object.entries(parsed)) {
      const item: unknown = raw

      if (k === "key" && isString(item)) key = item

      if (k === "label" && isString(item)) label = item

      if (k === "kind" && isString(item)) kind = item

      if (k === "html" && isString(item)) html = item

      if (k === "value") value = toFieldValue(JSON.stringify(item))
    }

    return { key, label, kind, value, html: html || undefined }
  } catch {
    return null
  }
}

function parseRenderedDocumentJSON(text: string): RenderedDocument | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const doc: RenderedDocument = {
      documentId: "",
      typeId: "",
      typeKey: "",
      typeLabel: "",
      typePlural: "",
      title: "",
      slug: "",
      locale: "",
      status: "",
      publicationState: "",
      isPreview: false,
      fields: [],
    }

    for (const [k, raw] of Object.entries(parsed)) {
      const item: unknown = raw

      if (k === "documentId" && isString(item)) doc.documentId = item

      if (k === "typeId" && isString(item)) doc.typeId = item

      if (k === "typeKey" && isString(item)) doc.typeKey = item

      if (k === "typeLabel" && isString(item)) doc.typeLabel = item

      if (k === "typePlural" && isString(item)) doc.typePlural = item

      if (k === "title" && isString(item)) doc.title = item

      if (k === "slug" && isString(item)) doc.slug = item

      if (k === "locale" && isString(item)) doc.locale = item

      if (k === "status" && isString(item)) doc.status = item

      if (k === "publicationState" && isString(item)) {
        doc.publicationState = item
      }

      if (k === "isPreview") doc.isPreview = item === true

      if (k === "description" && isString(item) && item) doc.description = item

      if (k === "seoTitle" && isString(item) && item) doc.seoTitle = item

      if (k === "seoDescription" && isString(item) && item) {
        doc.seoDescription = item
      }

      if (k === "fields" && Array.isArray(item)) {
        for (const entry of item) {
          const parsedField = parseRenderedFieldJSON(JSON.stringify(entry))

          if (parsedField) doc.fields.push(parsedField)
        }
      }
    }

    return doc.documentId ? doc : null
  } catch {
    return null
  }
}

function parseRowStatus(raw: string): RevisionRowDiff["status"] {
  if (
    raw === "added" ||
    raw === "removed" ||
    raw === "moved" ||
    raw === "changed"
  ) {
    return raw
  }

  return "unchanged"
}

function parseRowDiffJSON(text: string): RevisionRowDiff | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const row: RevisionRowDiff = {
      rowId: "",
      status: "unchanged",
      leftIndex: 0,
      rightIndex: 0,
    }

    for (const [k, raw] of Object.entries(parsed)) {
      const item: unknown = raw

      if (k === "rowId" && isString(item)) row.rowId = item

      if (k === "status" && isString(item)) row.status = parseRowStatus(item)

      if (k === "leftIndex" && isNumber(item)) row.leftIndex = item

      if (k === "rightIndex" && isNumber(item)) row.rightIndex = item

      if (k === "leftValue" && isString(item) && item) row.leftValue = item

      if (k === "rightValue" && isString(item) && item) row.rightValue = item
    }

    return row.rowId ? row : null
  } catch {
    return null
  }
}

function parseFieldDiffJSON(text: string): RevisionFieldDiff | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const field: RevisionFieldDiff = {
      fieldKey: "",
      label: "",
      changed: false,
      leftValue: "",
      rightValue: "",
    }

    for (const [k, raw] of Object.entries(parsed)) {
      const item: unknown = raw

      if (k === "fieldId" && isString(item) && item) field.fieldId = item

      if (k === "fieldKey" && isString(item)) field.fieldKey = item

      if (k === "leftKey" && isString(item) && item) field.leftKey = item

      if (k === "rightKey" && isString(item) && item) field.rightKey = item

      if (k === "label" && isString(item)) field.label = item

      if (k === "leftLabel" && isString(item) && item) field.leftLabel = item

      if (k === "rightLabel" && isString(item) && item) {
        field.rightLabel = item
      }

      if (k === "renamed" && item === true) field.renamed = true

      if (k === "changed") field.changed = item === true

      if (k === "leftValue" && isString(item)) field.leftValue = item

      if (k === "rightValue" && isString(item)) field.rightValue = item

      if (k === "rows" && Array.isArray(item)) {
        const rows: RevisionRowDiff[] = []

        for (const entry of item) {
          const parsedRow = parseRowDiffJSON(JSON.stringify(entry))

          if (parsedRow) rows.push(parsedRow)
        }

        if (rows.length > 0) field.rows = rows
      }
    }

    return field
  } catch {
    return null
  }
}

export async function fetchLivePreview(
  url: string,
): Promise<RenderedDocument | null> {
  try {
    const response = await fetch(url, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    })

    if (!response.ok) return null

    const parsed: unknown = JSON.parse(await response.text())

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    for (const [k, raw] of Object.entries(parsed)) {
      if (k === "document") {
        return parseRenderedDocumentJSON(JSON.stringify(raw))
      }
    }
  } catch {
    return null
  }

  return null
}

export async function fetchRevisionDiff(
  url: string,
): Promise<RevisionDiff | null> {
  try {
    const response = await fetch(url, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    })

    if (!response.ok) return null

    const parsed: unknown = JSON.parse(await response.text())

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const diff: RevisionDiff = {
      leftRevisionId: "",
      rightRevisionId: "",
      fields: [],
    }

    for (const [k, raw] of Object.entries(parsed)) {
      const item: unknown = raw

      if (k === "leftRevisionId" && isString(item)) diff.leftRevisionId = item

      if (k === "rightRevisionId" && isString(item)) diff.rightRevisionId = item

      if (k === "fields" && Array.isArray(item)) {
        for (const entry of item) {
          const field = parseFieldDiffJSON(JSON.stringify(entry))

          if (field) diff.fields.push(field)
        }
      }
    }

    return diff
  } catch {
    return null
  }
}
