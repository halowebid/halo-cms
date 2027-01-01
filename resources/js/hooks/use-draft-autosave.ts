import { nanoid } from "nanoid"
import { useRef, useState } from "react"

import type { Entry, Field, FieldValue, PostType } from "@/types/content"

import { useEventCallback } from "@/hooks/use-event-callback"
import { postDraftAutosave } from "@/lib/autosave"

export type AutosaveStatus = "idle" | "saving" | "saved" | "conflict" | "error"

interface DiffResult {
  changes: Record<string, FieldValue>
  clear: string[]
}

export function useDraftAutosave({
  base,
  postType,
  entry,
  currentLocale,
  computeDiff,
  onSaved,
}: {
  base: string
  postType: PostType
  entry?: Entry
  currentLocale: string
  computeDiff: (
    fields: Field[],
    values: Record<string, FieldValue>,
    baseline?: Entry,
  ) => DiffResult
  onSaved?: (draftId: string) => void
}) {
  const [savedValues, setSavedValues] = useState<Record<string, FieldValue>>(
    () => entry?.values ?? {},
  )

  const [draftId, setDraftId] = useState<string>(() => entry?.draftId ?? "")
  const [operationId, setOperationId] = useState(() => nanoid())
  const [status, setStatus] = useState<AutosaveStatus>("idle")
  const [note, setNote] = useState("")
  const timerRef = useRef<number | null>(null)
  const draftIdRef = useRef(draftId)
  const versionRef = useRef(entry?.version ?? "")
  const savedValuesRef = useRef(savedValues)
  const pendingValuesRef = useRef<Record<string, FieldValue> | null>(null)
  const firstEditRef = useRef<number | null>(null)
  const inFlightRef = useRef(false)
  const dueRef = useRef(false)

  const cancel = useEventCallback(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current)
      timerRef.current = null
    }

    pendingValuesRef.current = null
    firstEditRef.current = null
    dueRef.current = false
  })

  const saveNow = useEventCallback(async () => {
    if (inFlightRef.current) {
      timerRef.current = null
      dueRef.current = true

      return
    }

    while (true) {
      if (timerRef.current !== null) window.clearTimeout(timerRef.current)
      timerRef.current = null
      const nextValues = pendingValuesRef.current

      if (entry?.status !== "draft" || nextValues === null) return
      pendingValuesRef.current = null
      firstEditRef.current = null
      dueRef.current = false

      const diff = computeDiff(postType.fields, nextValues, {
        ...entry,
        values: savedValuesRef.current,
      })

      if (Object.keys(diff.changes).length === 0 && diff.clear.length === 0) {
        return
      }

      inFlightRef.current = true
      setStatus("saving")

      const response = await postDraftAutosave(`${base}/${entry.id}/autosave`, {
        schemaRevision: postType.activeId,
        expectedDraft: draftIdRef.current,
        expectedVersion: versionRef.current,
        operationId: nanoid(),
        locale: currentLocale,
        changesJson: JSON.stringify(diff.changes),
        clearJson: JSON.stringify(diff.clear),
      })

      inFlightRef.current = false

      if (response.ok) {
        draftIdRef.current = response.draftId
        versionRef.current = response.version
        savedValuesRef.current = nextValues
        setDraftId(response.draftId)
        setSavedValues(nextValues)
        setOperationId(nanoid())
        setStatus("saved")
        setNote(response.savedAt)
        onSaved?.(response.draftId)

        if (dueRef.current) continue

        return
      }

      if (timerRef.current !== null) window.clearTimeout(timerRef.current)
      timerRef.current = null
      dueRef.current = false
      setStatus(response.conflict ? "conflict" : "error")
      setNote(response.message)

      return
    }
  })

  const schedule = useEventCallback(
    (nextValues: Record<string, FieldValue>) => {
      if (entry?.status !== "draft") return
      pendingValuesRef.current = nextValues
      const now = Date.now()
      const firstEdit = firstEditRef.current ?? now
      firstEditRef.current = firstEdit

      if (timerRef.current !== null) window.clearTimeout(timerRef.current)
      timerRef.current = window.setTimeout(
        () => void saveNow(),
        Math.max(0, Math.min(2000, firstEdit + 30000 - now)),
      )
    },
  )

  const markCopied = useEventCallback((values: Record<string, FieldValue>) => {
    void navigator.clipboard?.writeText(JSON.stringify(values, null, 2))
    setNote("Unsaved edits copied to clipboard.")
  })

  return {
    draftId,
    savedValues,
    operationId,
    status,
    note,
    cancel,
    schedule,
    markCopied,
  }
}
