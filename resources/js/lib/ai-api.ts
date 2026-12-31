import { xsrfToken } from "@/lib/autosave"
import { isString } from "@/lib/stylex"

export interface SchemaProposalSummary {
  id: string
  prompt: string
  label: string
  plural: string
  key: string
  kind: string
  fieldCount: number
  status: string
  createdTypeId: string
  errorMessage: string
}

export interface TranslationLocaleStatus {
  locale: string
  status: string
  error: string
}

export interface TranslationJobSummary {
  id: string
  sourceLocale: string
  targetLocales: string[]
  status: string
  progress: TranslationLocaleStatus[]
}

export interface MediaAIJobSummary {
  id: string
  assetId: string
  mode: string
  status: string
  generatedAlt: string
  errorMessage: string
}

function parseErrorMessageJSON(text: string): string {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return ""

    for (const [k, raw] of Object.entries(parsed)) {
      const val: unknown = raw

      if (k === "message" && isString(val)) return val
    }
  } catch {
    return ""
  }

  return ""
}

function parseSchemaProposalJSON(text: string): SchemaProposalSummary | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const out: SchemaProposalSummary = {
      id: "",
      prompt: "",
      label: "",
      plural: "",
      key: "",
      kind: "",
      fieldCount: 0,
      status: "",
      createdTypeId: "",
      errorMessage: "",
    }

    for (const [k, raw] of Object.entries(parsed)) {
      const val: unknown = raw

      if (k === "id" && isString(val)) out.id = val

      if (k === "prompt" && isString(val)) out.prompt = val

      if (k === "label" && isString(val)) out.label = val

      if (k === "plural" && isString(val)) out.plural = val

      if (k === "key" && isString(val)) out.key = val

      if (k === "kind" && isString(val)) out.kind = val

      if (k === "fields" && Array.isArray(val)) out.fieldCount = val.length

      if (k === "status" && isString(val)) out.status = val

      if (k === "createdTypeId" && isString(val)) out.createdTypeId = val

      if (k === "errorMessage" && isString(val)) out.errorMessage = val
    }

    return out.id ? out : null
  } catch {
    return null
  }
}

function parseTranslationLocaleJSON(
  text: string,
): TranslationLocaleStatus | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const out: TranslationLocaleStatus = { locale: "", status: "", error: "" }

    for (const [k, raw] of Object.entries(parsed)) {
      const val: unknown = raw

      if (k === "locale" && isString(val)) out.locale = val

      if (k === "status" && isString(val)) out.status = val

      if (k === "error" && isString(val)) out.error = val
    }

    return out.locale ? out : null
  } catch {
    return null
  }
}

function parseTranslationJobJSON(text: string): TranslationJobSummary | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const out: TranslationJobSummary = {
      id: "",
      sourceLocale: "",
      targetLocales: [],
      status: "",
      progress: [],
    }

    for (const [k, raw] of Object.entries(parsed)) {
      const val: unknown = raw

      if (k === "id" && isString(val)) out.id = val

      if (k === "sourceLocale" && isString(val)) out.sourceLocale = val

      if (k === "status" && isString(val)) out.status = val

      if (k === "targetLocales" && Array.isArray(val)) {
        out.targetLocales = val.filter((item): item is string => isString(item))
      }

      if (k === "progress" && Array.isArray(val)) {
        for (const entry of val) {
          const parsedItem = parseTranslationLocaleJSON(JSON.stringify(entry))

          if (parsedItem) out.progress.push(parsedItem)
        }
      }
    }

    return out.id ? out : null
  } catch {
    return null
  }
}

function parseMediaAIJobJSON(text: string): MediaAIJobSummary | null {
  try {
    const parsed: unknown = JSON.parse(text)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return null

    const out: MediaAIJobSummary = {
      id: "",
      assetId: "",
      mode: "",
      status: "",
      generatedAlt: "",
      errorMessage: "",
    }

    for (const [k, raw] of Object.entries(parsed)) {
      const val: unknown = raw

      if (k === "id" && isString(val)) out.id = val

      if (k === "assetId" && isString(val)) out.assetId = val

      if (k === "mode" && isString(val)) out.mode = val

      if (k === "status" && isString(val)) out.status = val

      if (k === "generatedAlt" && isString(val)) out.generatedAlt = val

      if (k === "errorMessage" && isString(val)) out.errorMessage = val
    }

    return out.id ? out : null
  } catch {
    return null
  }
}

interface TextFetchResult {
  ok: boolean
  text: string
  error: string
}

async function getJSONText(url: string): Promise<TextFetchResult> {
  try {
    const res = await fetch(url, {
      credentials: "same-origin",
      headers: { Accept: "application/json" },
    })

    if (!res.ok) {
      const errBody = await res.text()
      const msg = parseErrorMessageJSON(errBody)

      return {
        ok: false,
        text: "",
        error: msg || `Request failed (${res.status}).`,
      }
    }

    return { ok: true, text: await res.text(), error: "" }
  } catch {
    return { ok: false, text: "", error: "Network error. Please try again." }
  }
}

async function postJSONText(
  url: string,
  payloadJSON?: string,
): Promise<TextFetchResult> {
  try {
    const res = await fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
        "X-XSRF-TOKEN": xsrfToken(),
      },
      body: payloadJSON ?? "{}",
    })

    if (!res.ok) {
      const errBody = await res.text()
      const msg = parseErrorMessageJSON(errBody)

      return {
        ok: false,
        text: "",
        error: msg || `Request failed (${res.status}).`,
      }
    }

    return { ok: true, text: await res.text(), error: "" }
  } catch {
    return { ok: false, text: "", error: "Network error. Please try again." }
  }
}

function extractFieldJSON(bodyText: string, key: string): string {
  try {
    const parsed: unknown = JSON.parse(bodyText)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return ""

    for (const [k, raw] of Object.entries(parsed)) {
      if (k === key) return JSON.stringify(raw)
    }
  } catch {
    return ""
  }

  return ""
}

function extractArrayItemsJSON(bodyText: string, key: string): string[] {
  try {
    const parsed: unknown = JSON.parse(bodyText)

    if (!(parsed instanceof Object) || Array.isArray(parsed)) return []

    for (const [k, raw] of Object.entries(parsed)) {
      if (k === key && Array.isArray(raw)) {
        return raw.map((item) => JSON.stringify(item))
      }
    }
  } catch {
    return []
  }

  return []
}

export async function listSchemaProposals(): Promise<{
  proposals: SchemaProposalSummary[]
  error: string
}> {
  const res = await getJSONText("/dashboard/post-types/ai-proposals")

  if (!res.ok) return { proposals: [], error: res.error }

  const proposals = extractArrayItemsJSON(res.text, "proposals")
    .map(parseSchemaProposalJSON)
    .filter((item): item is SchemaProposalSummary => item !== null)

  return { proposals, error: "" }
}

export async function createSchemaProposal(prompt: string): Promise<{
  proposal: SchemaProposalSummary | null
  error: string
}> {
  const res = await postJSONText(
    "/dashboard/post-types/ai-proposals",
    JSON.stringify({ prompt }),
  )

  if (!res.ok) return { proposal: null, error: res.error }

  const raw = extractFieldJSON(res.text, "proposal")

  return { proposal: raw ? parseSchemaProposalJSON(raw) : null, error: "" }
}

export async function confirmSchemaProposal(id: string): Promise<{
  proposal: SchemaProposalSummary | null
  error: string
}> {
  const res = await postJSONText(
    `/dashboard/post-types/ai-proposals/${encodeURIComponent(id)}/confirm`,
  )

  if (!res.ok) return { proposal: null, error: res.error }

  const raw = extractFieldJSON(res.text, "proposal")

  return { proposal: raw ? parseSchemaProposalJSON(raw) : null, error: "" }
}

export async function cancelSchemaProposal(id: string): Promise<{
  proposal: SchemaProposalSummary | null
  error: string
}> {
  const res = await postJSONText(
    `/dashboard/post-types/ai-proposals/${encodeURIComponent(id)}/cancel`,
  )

  if (!res.ok) return { proposal: null, error: res.error }

  const raw = extractFieldJSON(res.text, "proposal")

  return { proposal: raw ? parseSchemaProposalJSON(raw) : null, error: "" }
}

export async function listTranslationJobs(
  base: string,
  entryId: string,
): Promise<{ jobs: TranslationJobSummary[]; error: string }> {
  const res = await getJSONText(`${base}/${entryId}/translation-jobs`)

  if (!res.ok) return { jobs: [], error: res.error }

  const jobs = extractArrayItemsJSON(res.text, "jobs")
    .map(parseTranslationJobJSON)
    .filter((item): item is TranslationJobSummary => item !== null)

  return { jobs, error: "" }
}

export async function submitTranslationJob(
  base: string,
  entryId: string,
  targetLocalesCsv: string,
): Promise<{ job: TranslationJobSummary | null; error: string }> {
  const res = await postJSONText(
    `${base}/${entryId}/translation-jobs`,
    JSON.stringify({ targetLocalesCsv }),
  )

  if (!res.ok) return { job: null, error: res.error }

  const raw = extractFieldJSON(res.text, "job")

  return { job: raw ? parseTranslationJobJSON(raw) : null, error: "" }
}

export async function listMediaAIJobs(): Promise<{
  jobs: MediaAIJobSummary[]
  error: string
}> {
  const res = await getJSONText("/dashboard/media/ai-metadata")

  if (!res.ok) return { jobs: [], error: res.error }

  const jobs = extractArrayItemsJSON(res.text, "jobs")
    .map(parseMediaAIJobJSON)
    .filter((item): item is MediaAIJobSummary => item !== null)

  return { jobs, error: "" }
}

export async function queueMediaAIBackfill(
  mode: "backfill" | "explicit",
  assetIdsCsv: string,
): Promise<{ jobs: MediaAIJobSummary[]; error: string }> {
  const res = await postJSONText(
    "/dashboard/media/ai-metadata/backfill",
    JSON.stringify({ mode, assetIdsCsv }),
  )

  if (!res.ok) return { jobs: [], error: res.error }

  const jobs = extractArrayItemsJSON(res.text, "jobs")
    .map(parseMediaAIJobJSON)
    .filter((item): item is MediaAIJobSummary => item !== null)

  return { jobs, error: "" }
}

export async function interruptMediaAIJob(jobId: string): Promise<{
  job: MediaAIJobSummary | null
  error: string
}> {
  const res = await postJSONText(
    `/dashboard/media/ai-metadata/${encodeURIComponent(jobId)}/interrupt`,
  )

  if (!res.ok) return { job: null, error: res.error }

  const raw = extractFieldJSON(res.text, "job")

  return { job: raw ? parseMediaAIJobJSON(raw) : null, error: "" }
}
