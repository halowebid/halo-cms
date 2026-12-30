import type { ChangeEvent } from "react"

import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { ReviewStage, ReviewWorkflow } from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

interface TypeSummary {
  id: string
  key: string
  label: string
  plural: string
}

export function WorkflowsIndex({
  workflows,
  postTypes,
  starterStages,
}: {
  workflows: ReviewWorkflow[]
  postTypes: TypeSummary[]
  starterStages: ReviewStage[]
}) {
  return (
    <Workspace title="Review workflows">
      <Stack>
        <Text tone="muted">
          Configure named editorial review stages, assign post types to a
          workflow, and optionally require a stage before entries can be
          published.
        </Text>
        <CreateWorkflowPanel
          postTypes={postTypes}
          starterStages={starterStages}
        />
        {workflows.length === 0 ? (
          <Box render={<section {...stylex.props(styles.card)} />}>
            <Text size="small" tone="muted">
              No custom review workflows configured yet. Post types use the
              default draft/in-review/approved stages until assigned.
            </Text>
          </Box>
        ) : (
          workflows.map((wf) => (
            <WorkflowCard key={wf.id} postTypes={postTypes} workflow={wf} />
          ))
        )}
      </Stack>
    </Workspace>
  )
}

export function WorkflowTypeCheckbox({
  postType,
  checked,
  onToggle,
}: {
  postType: TypeSummary
  checked: boolean
  onToggle: (typeId: string, checked: boolean) => void
}) {
  const handleChange = useEventCallback((next: boolean) => {
    onToggle(postType.id, next)
  })

  return (
    <HStack>
      <Checkbox
        id={`wf-type-${postType.id}`}
        checked={checked}
        onCheckedChange={handleChange}
      />
      <Label htmlFor={`wf-type-${postType.id}`}>{postType.plural}</Label>
    </HStack>
  )
}

export function CreateWorkflowPanel({
  postTypes,
  starterStages,
}: {
  postTypes: TypeSummary[]
  starterStages: ReviewStage[]
}) {
  const [stagesJson, setStagesJson] = useState(() =>
    JSON.stringify(starterStages, null, 2),
  )

  const [selectedTypes, setSelectedTypes] = useState<string[]>([])

  const [requiredStage, setRequiredStage] = useState(
    () => starterStages.at(-1)?.key ?? "",
  )

  const toggleType = useEventCallback((typeId: string, checked: boolean) => {
    setSelectedTypes((prev) =>
      checked
        ? prev.includes(typeId)
          ? prev
          : [...prev, typeId]
        : prev.filter((id) => id !== typeId),
    )
  })

  const handleRequiredChange = useEventCallback((value: string | null) => {
    setRequiredStage(value ?? "")
  })

  const handleStagesChange = useEventCallback(
    (event: ChangeEvent<HTMLTextAreaElement>) => {
      setStagesJson(event.target.value)
    },
  )

  const selectedSet = new Set(selectedTypes)
  const matchedStage = starterStages.find((st) => st.key === requiredStage)
  const requiredLabel = matchedStage ? matchedStage.name : "No publish gate"

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Create review workflow</h2>} />
        <Form action="/dashboard/workflows" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <input
                type="hidden"
                name="typeIdsJson"
                value={JSON.stringify(selectedTypes)}
              />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="wf-name">Workflow name</Label>
                  <Input
                    id="wf-name"
                    name="name"
                    placeholder="Editorial review"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="wf-gate">Required stage for publish</Label>
                  <Select
                    name="requiredPublishStage"
                    value={requiredStage}
                    onValueChange={handleRequiredChange}
                  >
                    <SelectTrigger id="wf-gate">
                      <SelectValue>{requiredLabel}</SelectValue>
                    </SelectTrigger>
                    <SelectPopup>
                      <SelectItem value="">No publish gate</SelectItem>
                      {starterStages.map((st) => (
                        <SelectItem key={st.key} value={st.key}>
                          {st.name}
                        </SelectItem>
                      ))}
                    </SelectPopup>
                  </Select>
                </Stack>
              </Box>
              <Stack>
                <Label htmlFor="wf-stages">Stages (JSON)</Label>
                <Textarea
                  id="wf-stages"
                  name="stagesJson"
                  rows={6}
                  value={stagesJson}
                  onChange={handleStagesChange}
                  required
                />
              </Stack>
              {postTypes.length > 0 && (
                <Stack>
                  <Label>Assigned post types</Label>
                  <HStack>
                    {postTypes.map((pt) => (
                      <WorkflowTypeCheckbox
                        key={pt.id}
                        checked={selectedSet.has(pt.id)}
                        postType={pt}
                        onToggle={toggleType}
                      />
                    ))}
                  </HStack>
                </Stack>
              )}
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Create workflow
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function WorkflowCard({
  workflow,
  postTypes,
}: {
  workflow: ReviewWorkflow
  postTypes: TypeSummary[]
}) {
  const typeMap = new Map(postTypes.map((pt) => [pt.id, pt.plural]))

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.row)} />}>
          <Stack>
            <HStack>
              <Heading render={<h2>{workflow.name}</h2>} />
              {workflow.requiredPublishStage && (
                <Badge variant="default">
                  Publish gate: {workflow.requiredPublishStage}
                </Badge>
              )}
            </HStack>
            <HStack>
              {workflow.stages.map((st) => (
                <Badge key={st.key} variant="secondary">
                  {st.name}
                  {st.requirePublishRight ? " (publisher)" : ""}
                </Badge>
              ))}
            </HStack>
            <Text size="small" tone="muted">
              Assigned types:{" "}
              {workflow.typeIds.length > 0
                ? workflow.typeIds.map((id) => typeMap.get(id) ?? id).join(", ")
                : "None"}
            </Text>
          </Stack>
          <Form action={`/dashboard/workflows/${workflow.id}`} method="delete">
            {({ processing }) => (
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Delete
              </Button>
            )}
          </Form>
        </Box>
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  card: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 4)`,
    maxInlineSize: "64rem",
  },
  grid: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    gridTemplateColumns: "repeat(auto-fit, minmax(14rem, 1fr))",
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
})

export { WorkflowsIndex as default }
