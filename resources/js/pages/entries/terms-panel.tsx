import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { TaxonomyWithTerms, Term } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

export function EntryTermsPanel({
  base,
  entryId,
  currentLocale,
  taxonomies,
  assignedTermIds,
}: {
  base: string
  entryId: string
  currentLocale: string
  taxonomies: TaxonomyWithTerms[]
  assignedTermIds: string[]
}) {
  const [selected, setSelected] = useState<string[]>(() => assignedTermIds)
  const selectedSet = new Set(selected)

  const toggleTerm = useEventCallback((termId: string) => {
    setSelected((prev) =>
      prev.includes(termId)
        ? prev.filter((id) => id !== termId)
        : [...prev, termId],
    )
  })

  if (taxonomies.length === 0) return null

  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h2>Taxonomies</h2>} />
        <Form action={`${base}/${entryId}/terms`} method="post">
          {({ processing }) => (
            <Stack>
              <input
                type="hidden"
                name="termIdsJson"
                value={JSON.stringify(selected)}
              />
              <input type="hidden" name="locale" value={currentLocale} />
              {taxonomies.map((tax) => (
                <Stack key={tax.id}>
                  <Text size="small" variant="label">
                    {tax.plural}
                  </Text>
                  {tax.terms.length === 0 ? (
                    <Text size="small" tone="muted">
                      No terms available.
                    </Text>
                  ) : (
                    <Box render={<div {...stylex.props(styles.termList)} />}>
                      {tax.terms.map((term) => (
                        <TermToggleOption
                          key={term.id}
                          term={term}
                          checked={selectedSet.has(term.id)}
                          onToggle={toggleTerm}
                        />
                      ))}
                    </Box>
                  )}
                </Stack>
              ))}
              <Box>
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Save terms
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function TermToggleOption({
  term,
  checked,
  onToggle,
}: {
  term: Term
  checked: boolean
  onToggle: (termId: string) => void
}) {
  const handleChange = useEventCallback(() => {
    onToggle(term.id)
  })

  return (
    <HStack>
      <Checkbox
        id={`entry-term-${term.id}`}
        checked={checked}
        onCheckedChange={handleChange}
      />
      <label htmlFor={`entry-term-${term.id}`} {...stylex.props(styles.label)}>
        {term.name}
      </label>
    </HStack>
  )
}

const styles = stylex.create({
  panel: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 3.5)`,
    maxInlineSize: "48rem",
  },
  termList: {
    display: "flex",
    flexWrap: "wrap",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  label: {
    fontSize: "0.875rem",
    color: tokens["--foreground"],
    cursor: "pointer",
  },
})
