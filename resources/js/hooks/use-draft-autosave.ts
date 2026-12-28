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
  const savedValuesRef = useRef(savedValues)

  const cancel = useEventCallback(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current)
      timerRef.current = null
    }
  })

  const saveNow = useEventCallback(
    async (nextValues: Record<string, FieldValue>) => {
      if (entry?.status !== "draft") return

      const diff = computeDiff(postType.fields, nextValues, {
        ...entry,
        values: savedValuesRef.current,
      })

      if (Object.keys(diff.changes).length === 0 && diff.clear.length === 0) {
        return
      }

      setStatus("saving")

      const response = await postDraftAutosave(`${base}/${entry.id}/autosave`, {
        schemaRevision: postType.activeId,
        expectedDraft: draftIdRef.current,
        operationId: nanoid(),
        locale: currentLocale,
        changesJson: JSON.stringify(diff.changes),
        clearJson: JSON.stringify(diff.clear),
      })

      if (response.ok) {
        draftIdRef.current = response.draftId
        savedValuesRef.current = nextValues
        setDraftId(response.draftId)
        setSavedValues(nextValues)
        setOperationId(nanoid())
        setStatus("saved")
        setNote(response.savedAt)

        return
      }

      setStatus(response.conflict ? "conflict" : "error")
      setNote(response.message)
    },
  )

  const schedule = useEventCallback(
    (nextValues: Record<string, FieldValue>) => {
      if (entry?.status !== "draft") return
      cancel()
      timerRef.current = window.setTimeout(() => {
        void saveNow(nextValues)
      }, 1500)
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
