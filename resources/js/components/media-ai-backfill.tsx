import { router } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { SparklesIcon } from "lucide-react"
import { useState } from "react"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import {
  type MediaAIJobSummary,
  interruptMediaAIJob,
  listMediaAIJobs,
  queueMediaAIBackfill,
} from "@/lib/ai-api"
import { tokens } from "@/styles/tokens.stylex"

export function MediaAIBackfillPanel() {
  const [jobs, setJobs] = useState<MediaAIJobSummary[]>([])
  const [loaded, setLoaded] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")

  const handleBackfill = useEventCallback(async () => {
    setBusy(true)
    setError("")

    try {
      const res = await queueMediaAIBackfill("backfill", "")

      if (res.error) {
        setError(res.error)
      } else {
        setJobs(res.jobs)
        setLoaded(true)
        router.reload()
      }
    } catch {
      setError("Could not start AI metadata backfill.")
    }

    setBusy(false)
  })

  const handleRefresh = useEventCallback(async () => {
    setBusy(true)
    setError("")

    try {
      const res = await listMediaAIJobs()

      if (res.error) {
        setError(res.error)
      } else {
        setJobs(res.jobs)
        setLoaded(true)
      }
    } catch {
      setError("Could not load AI metadata jobs.")
    }

    setBusy(false)
  })

  const handleInterrupt = useEventCallback(async (jobId: string) => {
    setBusy(true)
    setError("")

    try {
      const res = await interruptMediaAIJob(jobId)

      if (res.error || !res.job) {
        setError(res.error || "Could not interrupt job.")
      } else {
        const updated = res.job

        setJobs((prev) =>
          prev.map((item) => (item.id === jobId ? updated : item)),
        )
      }
    } catch {
      setError("Could not interrupt job.")
    }

    setBusy(false)
  })

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <HStack>
          <Heading render={<h2>AI metadata backfill</h2>} />
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy}
            onClick={handleBackfill}
          >
            <SparklesIcon size={14} aria-hidden />
            Backfill missing alt text
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={busy}
            onClick={handleRefresh}
          >
            {loaded ? "Refresh jobs" : "View recent jobs"}
          </Button>
        </HStack>
        <Text size="small" tone="muted">
          Fills missing alternative text on supported images while preserving
          existing captions.
        </Text>
        {error && (
          <Text role="alert" size="small" tone="destructive">
            {error}
          </Text>
        )}
        {loaded && jobs.length === 0 && (
          <Text size="small" tone="muted">
            No AI metadata jobs recorded yet.
          </Text>
        )}
        {jobs.slice(0, 6).map((job) => (
          <MediaAIJobRow
            key={job.id}
            busy={busy}
            job={job}
            onInterrupt={handleInterrupt}
          />
        ))}
      </Stack>
    </Box>
  )
}

export function MediaAIJobRow({
  job,
  busy,
  onInterrupt,
}: {
  job: MediaAIJobSummary
  busy: boolean
  onInterrupt: (jobId: string) => void
}) {
  const handleInterruptClick = useEventCallback(() => {
    onInterrupt(job.id)
  })

  const canInterrupt = job.status === "queued" || job.status === "running"

  return (
    <Box render={<div {...stylex.props(styles.item)} />}>
      <HStack>
        <Text size="small" variant="label">
          Asset {job.assetId}
        </Text>
        <Badge variant="secondary">{job.status}</Badge>
        <Badge variant="outline">{job.mode}</Badge>
        {job.generatedAlt && (
          <Text size="small" tone="muted">
            {job.generatedAlt}
          </Text>
        )}
        {job.errorMessage && (
          <Text size="small" tone="destructive">
            {job.errorMessage}
          </Text>
        )}
        {canInterrupt && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy}
            onClick={handleInterruptClick}
          >
            Interrupt
          </Button>
        )}
      </HStack>
    </Box>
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
