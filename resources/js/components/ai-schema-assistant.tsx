import { router } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { SparklesIcon } from "lucide-react"
import { useState } from "react"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import {
  type SchemaProposalSummary,
  cancelSchemaProposal,
  confirmSchemaProposal,
  createSchemaProposal,
  listSchemaProposals,
} from "@/lib/ai-api"
import { tokens } from "@/styles/tokens.stylex"

export function AISchemaAssistantPanel() {
  const [open, setOpen] = useState(false)
  const [prompt, setPrompt] = useState("")
  const [proposals, setProposals] = useState<SchemaProposalSummary[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")

  const toggleOpen = useEventCallback(async () => {
    const next = !open

    setOpen(next)

    if (!next) return

    setBusy(true)
    setError("")

    try {
      const res = await listSchemaProposals()

      if (res.error) setError(res.error)
      else setProposals(res.proposals)
    } catch {
      setError("Could not load schema proposals.")
    }

    setBusy(false)
  })

  const handlePromptChange = useEventCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      setPrompt(event.target.value)
    },
  )

  const handlePropose = useEventCallback(
    async (event: React.FormEvent<HTMLFormElement>) => {
      event.preventDefault()

      if (!prompt.trim()) return

      setBusy(true)
      setError("")

      try {
        const res = await createSchemaProposal(prompt.trim())

        if (res.error || !res.proposal) {
          setError(res.error || "Could not create schema proposal.")
        } else {
          const created = res.proposal

          setPrompt("")
          setProposals((prev) => [created, ...prev])
        }
      } catch {
        setError("Could not create schema proposal.")
      }

      setBusy(false)
    },
  )

  const handleConfirm = useEventCallback(async (id: string) => {
    setBusy(true)
    setError("")

    try {
      const res = await confirmSchemaProposal(id)

      if (res.error || !res.proposal) {
        setError(res.error || "Could not confirm proposal.")
      } else {
        const confirmed = res.proposal

        setProposals((prev) =>
          prev.map((item) => (item.id === id ? confirmed : item)),
        )
        router.reload()
      }
    } catch {
      setError("Could not confirm proposal.")
    }

    setBusy(false)
  })

  const handleCancel = useEventCallback(async (id: string) => {
    setBusy(true)
    setError("")

    try {
      const res = await cancelSchemaProposal(id)

      if (res.error || !res.proposal) {
        setError(res.error || "Could not cancel proposal.")
      } else {
        const cancelled = res.proposal

        setProposals((prev) =>
          prev.map((item) => (item.id === id ? cancelled : item)),
        )
      }
    } catch {
      setError("Could not cancel proposal.")
    }

    setBusy(false)
  })

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <HStack>
          <Heading render={<h2>AI schema assistant</h2>} />
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={toggleOpen}
          >
            <SparklesIcon size={14} aria-hidden />
            {open ? "Hide assistant" : "Propose schema with AI"}
          </Button>
        </HStack>
        <Text size="small" tone="muted">
          Draft a content type proposal and review its fields before confirming
          schema creation.
        </Text>
        {open && (
          <Stack>
            <form onSubmit={handlePropose}>
              <Stack>
                <Label htmlFor="ai-schema-prompt">Describe content type</Label>
                <HStack>
                  <Input
                    id="ai-schema-prompt"
                    value={prompt}
                    placeholder="e.g. Case Study with client name, summary, and publish date"
                    maxLength={2000}
                    onChange={handlePromptChange}
                  />
                  <Button
                    type="submit"
                    size="sm"
                    disabled={busy || !prompt.trim()}
                  >
                    Propose
                  </Button>
                </HStack>
              </Stack>
            </form>
            {error && (
              <Text role="alert" size="small" tone="destructive">
                {error}
              </Text>
            )}
            {proposals.map((proposal) => (
              <SchemaProposalRow
                key={proposal.id}
                busy={busy}
                proposal={proposal}
                onCancel={handleCancel}
                onConfirm={handleConfirm}
              />
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function SchemaProposalRow({
  proposal,
  busy,
  onConfirm,
  onCancel,
}: {
  proposal: SchemaProposalSummary
  busy: boolean
  onConfirm: (id: string) => void
  onCancel: (id: string) => void
}) {
  const handleConfirmClick = useEventCallback(() => {
    onConfirm(proposal.id)
  })

  const handleCancelClick = useEventCallback(() => {
    onCancel(proposal.id)
  })

  return (
    <Box render={<div {...stylex.props(styles.item)} />}>
      <Stack>
        <HStack>
          <Text variant="label">{proposal.label || proposal.key}</Text>
          <Text size="small" tone="muted">
            {proposal.key} · {proposal.fieldCount} fields
          </Text>
          <Badge variant="secondary">{proposal.status}</Badge>
        </HStack>
        <Text size="small" tone="muted">
          {proposal.prompt}
        </Text>
        {proposal.errorMessage && (
          <Text size="small" tone="destructive">
            {proposal.errorMessage}
          </Text>
        )}
        {proposal.status === "pending" && (
          <HStack>
            <Button
              type="button"
              size="sm"
              disabled={busy}
              onClick={handleConfirmClick}
            >
              Confirm and create type
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={handleCancelClick}
            >
              Cancel proposal
            </Button>
          </HStack>
        )}
      </Stack>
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
    marginBlockEnd: "1rem",
  },
  item: {
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: "0.75rem",
  },
})
