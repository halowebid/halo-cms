import * as stylex from "@stylexjs/stylex"
import { LanguagesIcon } from "lucide-react"
import { useState } from "react"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import {
  type TranslationJobSummary,
  listTranslationJobs,
  submitTranslationJob,
} from "@/lib/ai-api"
import { tokens } from "@/styles/tokens.stylex"

export function TranslationJobsPanel({
  base,
  entryId,
  defaultLocale,
  locales,
}: {
  base: string
  entryId: string
  defaultLocale: string
  locales: string[]
}) {
  const targetOptions = locales.filter((loc) => loc !== defaultLocale)
  const [selectedLocales, setSelectedLocales] = useState<string[]>([])
  const [jobs, setJobs] = useState<TranslationJobSummary[]>([])
  const [loaded, setLoaded] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")

  const selectedSet = new Set(selectedLocales)

  const toggleLocale = useEventCallback((locale: string, checked: boolean) => {
    setSelectedLocales((prev) =>
      checked
        ? prev.includes(locale)
          ? prev
          : [...prev, locale]
        : prev.filter((item) => item !== locale),
    )
  })

  const handleSubmit = useEventCallback(async () => {
    if (selectedLocales.length === 0) return

    setBusy(true)
    setError("")

    try {
      const res = await submitTranslationJob(
        base,
        entryId,
        selectedLocales.join(","),
      )

      if (res.error || !res.job) {
        setError(res.error || "Could not submit translation job.")
      } else {
        const created = res.job

        setJobs((prev) => [created, ...prev])
        setLoaded(true)
        setSelectedLocales([])
      }
    } catch {
      setError("Could not submit translation job.")
    }

    setBusy(false)
  })

  const handleRefresh = useEventCallback(async () => {
    setBusy(true)
    setError("")

    try {
      const res = await listTranslationJobs(base, entryId)

      if (res.error) {
        setError(res.error)
      } else {
        setJobs(res.jobs)
        setLoaded(true)
      }
    } catch {
      setError("Could not load translation jobs.")
    }

    setBusy(false)
  })

  if (targetOptions.length === 0) return null

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <HStack>
          <Heading render={<h3>AI translation jobs</h3>} />
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={busy}
            onClick={handleRefresh}
          >
            {loaded ? "Refresh jobs" : "View jobs"}
          </Button>
        </HStack>
        <Text size="small" tone="muted">
          Translate text fields from {defaultLocale || "default"} into selected
          target locales while preserving relations, media, and non-text fields.
        </Text>
        <HStack>
          {targetOptions.map((loc) => (
            <LocaleCheckbox
              key={loc}
              checked={selectedSet.has(loc)}
              locale={loc}
              onToggle={toggleLocale}
            />
          ))}
        </HStack>
        <HStack>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy || selectedLocales.length === 0}
            onClick={handleSubmit}
          >
            <LanguagesIcon size={14} aria-hidden />
            Translate selected ({selectedLocales.length})
          </Button>
        </HStack>
        {error && (
          <Text role="alert" size="small" tone="destructive">
            {error}
          </Text>
        )}
        {jobs.slice(0, 5).map((job) => (
          <Box key={job.id} render={<div {...stylex.props(styles.item)} />}>
            <Stack>
              <HStack>
                <Text size="small" variant="label">
                  {job.sourceLocale} → {job.targetLocales.join(", ")}
                </Text>
                <Badge variant="secondary">{job.status}</Badge>
              </HStack>
              {job.progress.length > 0 && (
                <HStack>
                  {job.progress.map((item) => (
                    <Badge key={item.locale} variant="outline">
                      {item.locale}: {item.status}
                    </Badge>
                  ))}
                </HStack>
              )}
            </Stack>
          </Box>
        ))}
      </Stack>
    </Box>
  )
}

export function LocaleCheckbox({
  locale,
  checked,
  onToggle,
}: {
  locale: string
  checked: boolean
  onToggle: (locale: string, checked: boolean) => void
}) {
  const handleChange = useEventCallback((next: boolean | "indeterminate") => {
    onToggle(locale, next === true)
  })

  return (
    <Label htmlFor={`translate-locale-${locale}`}>
      <Checkbox
        id={`translate-locale-${locale}`}
        checked={checked}
        onCheckedChange={handleChange}
      />
      {locale}
    </Label>
  )
}

const styles = stylex.create({
  card: {
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    backgroundColor: tokens["--card"],
    padding: "1rem",
  },
  item: {
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: "0.5rem 0.75rem",
  },
})
