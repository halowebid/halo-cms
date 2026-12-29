import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useId, useState } from "react"

import { FormErrors } from "@/components/content-page"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

export interface InverseRelation {
  key: string
  sourceTypeId: string
  fieldId: string
  sourceLabel: string
  sourcePlural: string
  cardinality: "one" | "many"
  sourceCardinality: "one" | "many"
  options: { id: string; title: string }[]
  selectedIds: string[]
}

const formOptions = {
  only: ["inverseRelations"],
  preserveState: true,
  preserveScroll: true,
}

export function InverseRelationsPanel({
  base,
  entryId,
  relations,
}: {
  base: string
  entryId: string
  relations: InverseRelation[]
}) {
  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h2>Linked drafts</h2>} />
        <Text size="small" tone="muted">
          Each update changes the selected linked drafts separately from this
          entry. Publish those drafts to make the changes public.
        </Text>
        {relations.map((relation) => (
          <InverseRelationForm
            key={JSON.stringify([
              relation.sourceTypeId,
              relation.fieldId,
              relation.selectedIds,
            ])}
            action={`${base}/${entryId}/inverse-relations`}
            relation={relation}
          />
        ))}
      </Stack>
    </Box>
  )
}

export function InverseRelationForm({
  action,
  relation,
}: {
  action: string
  relation: InverseRelation
}) {
  const [selected, setSelected] = useState(() => relation.selectedIds)
  const groupId = useId()

  const selectedSet = new Set(selected)

  const missingIds = selected.filter(
    (id) => !relation.options.some((option) => option.id === id),
  )

  const toggle = useEventCallback((id: string, checked: boolean) => {
    if (checked && relation.cardinality === "one") {
      setSelected([id])

      return
    }

    setSelected((previous) =>
      checked ? [...previous, id] : previous.filter((item) => item !== id),
    )
  })

  return (
    <Form action={action} method="post" options={formOptions}>
      {({ errors, processing }) => (
        <Stack>
          <Heading
            render={
              <h3>
                {relation.sourcePlural} — {relation.key}
              </h3>
            }
          />
          <Text size="small" tone="muted">
            {relation.cardinality === "one"
              ? `Choose up to one ${relation.sourceLabel}.`
              : `Choose the ${relation.sourcePlural} that link to this entry.`}
          </Text>
          {relation.sourceCardinality === "one" && (
            <Text size="small" tone="muted">
              Each {relation.sourceLabel} can link to one entry through this
              field. Selecting one may replace its existing link.
            </Text>
          )}
          {missingIds.length > 0 && (
            <Text role="alert" size="small" tone="destructive">
              Some linked drafts are not available in this list. Their links
              will remain selected. Reload this page before updating.
            </Text>
          )}
          <FormErrors errors={errors} />
          <input
            type="hidden"
            name="sourceTypeId"
            value={relation.sourceTypeId}
          />
          <input type="hidden" name="fieldId" value={relation.fieldId} />
          <input
            type="hidden"
            name="expectedIdsJson"
            value={JSON.stringify(relation.selectedIds)}
          />
          <input
            type="hidden"
            name="sourceIdsJson"
            value={JSON.stringify(selected)}
          />
          {relation.options.length === 0 ? (
            <Text size="small" tone="muted">
              No {relation.sourcePlural} available.
            </Text>
          ) : (
            <fieldset>
              <legend>
                {relation.sourcePlural} — {relation.key}
              </legend>
              <Stack>
                {relation.options.map((option, index) => (
                  <InverseRelationOption
                    key={option.id}
                    id={`${groupId}-${index}`}
                    option={option}
                    checked={selectedSet.has(option.id)}
                    disabled={processing}
                    onToggle={toggle}
                  />
                ))}
              </Stack>
            </fieldset>
          )}
          <Box>
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={processing || missingIds.length > 0}
            >
              {processing
                ? "Updating linked drafts..."
                : `Update ${relation.sourcePlural}`}
            </Button>
          </Box>
        </Stack>
      )}
    </Form>
  )
}

export function InverseRelationOption({
  id,
  option,
  checked,
  disabled,
  onToggle,
}: {
  id: string
  option: { id: string; title: string }
  checked: boolean
  disabled: boolean
  onToggle: (id: string, checked: boolean) => void
}) {
  const handleChange = useEventCallback((next: boolean) => {
    onToggle(option.id, next)
  })

  return (
    <Box render={<div {...stylex.props(styles.row)} />}>
      <Checkbox
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={handleChange}
      />
      <label htmlFor={id} {...stylex.props(styles.label)}>
        {option.title}
      </label>
    </Box>
  )
}

const styles = stylex.create({
  row: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: "0.625rem",
  },
  panel: {
    borderColor: tokens["--border"],
    borderRadius: "calc(var(--radius) + 0.5rem)",
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 3.5)`,
    minInlineSize: 0,
    overflowWrap: "anywhere",
  },
  label: {
    fontSize: "0.875rem",
    color: tokens["--foreground"],
    cursor: "pointer",
  },
})
