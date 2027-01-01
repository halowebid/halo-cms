import { isString } from "@/lib/stylex"

export interface AutosavePayload {
  schemaRevision: string
  expectedVersion: string
  expectedDraft: string
  operationId: string
  locale: string
  changesJson: string
  clearJson: string
}

export type AutosaveResponse =
  | { ok: true; version: string; draftId: string; savedAt: string }
  | { ok: false; conflict: boolean; message: string }

interface ParsedAutosaveBody {
  version: string
  draftId: string
  savedAt: string
  error: string
}

export function xsrfToken(): string {
  const cookie = document.cookie
    .split("; ")
    .find((part) => part.startsWith("XSRF-TOKEN="))

  if (!cookie) return ""

  try {
    return decodeURIComponent(cookie.slice("XSRF-TOKEN=".length))
  } catch {
    return ""
  }
}

function parseAutosaveBody(text: string): ParsedAutosaveBody {
  const result: ParsedAutosaveBody = {
    version: "",
    draftId: "",
    savedAt: "",
    error: "",
  }

  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return result

    for (const [key, rawValue] of Object.entries(parsed)) {
      const value: unknown = rawValue

      if (!isString(value)) continue

      if (key === "draftId") result.draftId = value

      if (key === "version") result.version = value

      if (key === "savedAt") result.savedAt = value

      if (key === "error") result.error = value
    }

    return result
  } catch {
    return result
  }
}

export async function postDraftAutosave(
  url: string,
  payload: AutosavePayload,
): Promise<AutosaveResponse> {
  try {
    const response = await fetch(url, {
      method: "POST",
      credentials: "same-origin",
      referrerPolicy: "no-referrer",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
        "X-XSRF-TOKEN": xsrfToken(),
      },
      body: JSON.stringify(payload),
    })

    if (!response.ok) {
      const errorBody = parseAutosaveBody(await response.text())

      const message =
        errorBody.error.length > 0
          ? errorBody.error
          : "Could not autosave draft."

      return { ok: false, conflict: response.status === 409, message }
    }

    const okBody = parseAutosaveBody(await response.text())

    if (okBody.draftId.length > 0 && okBody.version.length > 0) {
      return {
        ok: true,
        version: okBody.version,
        draftId: okBody.draftId,
        savedAt: okBody.savedAt,
      }
    }

    return {
      ok: false,
      conflict: false,
      message: "Unexpected autosave response.",
    }
  } catch {
    return {
      ok: false,
      conflict: false,
      message: "Network issue while autosaving. Keep editing or save manually.",
    }
  }
}
