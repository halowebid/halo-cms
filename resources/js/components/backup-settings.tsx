import { useState, type ChangeEvent } from "react"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { xsrfToken } from "@/lib/autosave"
import { isNumber, isString } from "@/lib/stylex"

interface BackupVariant {
  id: string
  locale: string
}

interface BackupPreview {
  variants: number
  missingVariants: BackupVariant[]
  documentConflicts: BackupVariant[]
  missingTypes: string[]
  schemaConflicts: string[]
  missingMedia: string[]
  mediaConflicts: string[]
}

function isBackupVariant<Value>(item: Value) {
  return (
    item instanceof Object &&
    "id" in item &&
    isString(item.id) &&
    "locale" in item &&
    isString(item.locale)
  )
}

function isPreview<Value>(value: Value): value is Value & BackupPreview {
  if (!(value instanceof Object) || Array.isArray(value)) return false
  const preview = Object.fromEntries(Object.entries(value))

  const strings = <Value,>(items: Value) =>
    Array.isArray(items) && items.every((item) => isString(item))

  const variants = <Item,>(items: Item) =>
    Array.isArray(items) && items.every(isBackupVariant)

  return (
    isNumber(preview.variants) &&
    strings(preview.missingTypes) &&
    strings(preview.schemaConflicts) &&
    strings(preview.missingMedia) &&
    strings(preview.mediaConflicts) &&
    variants(preview.missingVariants) &&
    variants(preview.documentConflicts)
  )
}

function errorMessage<Value>(value: Value): string {
  if (!(value instanceof Object) || Array.isArray(value))
    return "Could not preview backup."

  if ("errors" in value && value.errors instanceof Object) {
    const messages = Object.values(value.errors).flatMap((entry) => {
      const item: unknown = entry

      if (isString(item)) return [item]

      if (Array.isArray(item)) {
        const messages: string[] = []

        for (const entry of item) {
          const message: unknown = entry

          if (isString(message)) messages.push(message)
        }

        return messages
      }

      return []
    })

    if (messages.length) return messages.join(" ")
  }

  if ("message" in value && isString(value.message)) return value.message

  if ("error" in value && isString(value.error)) return value.error

  return "Could not preview backup."
}

export function BackupSettings() {
  const [file, setFile] = useState<File | null>(null)
  const [preview, setPreview] = useState<BackupPreview | null>(null)
  const [error, setError] = useState("")
  const [processing, setProcessing] = useState(false)

  const selectFile = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setFile(event.currentTarget.files?.[0] ?? null)
      setPreview(null)
      setError("")
    },
  )

  const previewBackup = useEventCallback(async () => {
    if (!file || processing) return
    setProcessing(true)
    setError("")
    setPreview(null)

    try {
      const bundleJson = await file.text()

      const response = await fetch("/dashboard/backups/preview", {
        method: "POST",
        credentials: "same-origin",
        referrerPolicy: "no-referrer",
        headers: {
          Accept: "application/json",
          "Content-Type": "application/json",
          "X-XSRF-TOKEN": xsrfToken(),
        },
        body: JSON.stringify({ bundleJson }),
      })

      if (!response.ok) {
        const body: unknown = await response.json().catch(() => null)
        setError(errorMessage(body))
      } else {
        const body: unknown = await response.json().catch(() => null)

        if (isPreview(body)) {
          setPreview(body)
        } else {
          setError("Unexpected backup preview response.")
        }
      }
    } catch {
      setError("Could not read the file or contact the server.")
    }

    setProcessing(false)
  })

  return (
    <Box render={<section aria-labelledby="backup-heading" />}>
      <Stack>
        <Heading render={<h2 id="backup-heading">Backups</h2>} />
        <Text tone="muted">
          Export site data or preview an export. Preview does not change your
          site.
        </Text>
        <Box>
          <Button
            variant="outline"
            render={
              <a href="/dashboard/backups/export.json" download>
                Export backup
              </a>
            }
          />
        </Box>
        <Label htmlFor="backup-file">Backup JSON file</Label>
        <Input
          id="backup-file"
          type="file"
          accept=".json,application/json"
          disabled={processing}
          onChange={selectFile}
        />
        <Box>
          <Button
            type="button"
            disabled={!file || processing}
            onClick={previewBackup}
          >
            {processing ? "Preparing preview…" : "Preview backup"}
          </Button>
        </Box>
        <Box aria-live="polite">
          {error && <Text tone="destructive">{error}</Text>}
          {preview && <BackupResults preview={preview} />}
        </Box>
      </Stack>
    </Box>
  )
}

export function BackupResults({ preview }: { preview: BackupPreview }) {
  const groups = [
    {
      label: "Missing document variants",
      items: preview.missingVariants.map(
        ({ id, locale }) => `${id} (${locale})`,
      ),
    },
    {
      label: "Document conflicts",
      items: preview.documentConflicts.map(
        ({ id, locale }) => `${id} (${locale})`,
      ),
    },
    { label: "Missing post types", items: preview.missingTypes },
    { label: "Schema conflicts", items: preview.schemaConflicts },
    { label: "Missing media", items: preview.missingMedia },
    { label: "Media conflicts", items: preview.mediaConflicts },
  ]

  return (
    <Stack>
      <Heading render={<h3>Preview results</h3>} />
      <Text>Document variants in backup: {preview.variants}</Text>
      {groups.map(({ label, items }) => (
        <Box key={label} render={<section />}>
          <Heading
            render={
              <h4>
                {label} ({items.length})
              </h4>
            }
          />
          {items.length ? (
            <Box render={<ul />}>
              {items.map((item) => (
                <Box key={item} render={<li />}>
                  {item}
                </Box>
              ))}
            </Box>
          ) : (
            <Text tone="muted">None</Text>
          )}
        </Box>
      ))}
    </Stack>
  )
}
