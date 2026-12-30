import { Form, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type {
  EditorialComment,
  EditorialReview,
  ReviewStage,
  ReviewWorkflow,
  StaffAssignee,
} from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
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
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

const fallbackStages: ReviewStage[] = [
  { key: "draft", name: "Draft", color: "slate", requirePublishRight: false },
  {
    key: "in_review",
    name: "In review",
    color: "amber",
    requirePublishRight: false,
  },
  {
    key: "approved",
    name: "Approved",
    color: "green",
    requirePublishRight: true,
  },
  {
    key: "changes_requested",
    name: "Changes requested",
    color: "rose",
    requirePublishRight: true,
  },
]

function stageLabel(stageKey: string, stages: ReviewStage[]): string {
  const found = stages.find((item) => item.key === stageKey)

  return found ? found.name : stageKey
}

export function WorkflowStageButton({
  action,
  locale,
  stage,
  label,
  variant = "outline",
}: {
  action: string
  locale: string
  stage: string
  label: string
  variant?: "default" | "outline"
}) {
  return (
    <Form action={action} method="post">
      {({ processing }) => (
        <>
          <input type="hidden" name="stage" value={stage} />
          <input type="hidden" name="locale" value={locale} />
          <Button
            type="submit"
            size="sm"
            variant={variant}
            disabled={processing}
          >
            {label}
          </Button>
        </>
      )}
    </Form>
  )
}

export function ReviewerAssignmentForm({
  action,
  entryId,
  locale,
  currentAssignee,
  staff,
}: {
  action: string
  entryId: string
  locale: string
  currentAssignee: string
  staff: StaffAssignee[]
}) {
  const [selectedAssignee, setSelectedAssignee] = useState<string | null>(null)
  const assignee = selectedAssignee ?? currentAssignee

  const handleAssigneeChange = useEventCallback((value: string | null) => {
    setSelectedAssignee(value ?? "")
  })

  const matched = staff.find((person) => person.subject === assignee)

  const selectedLabel = matched
    ? matched.name
      ? `${matched.name} (${matched.email})`
      : matched.email
    : "Unassigned"

  return (
    <Form action={action} method="post">
      {({ processing }) => (
        <Box render={<div {...stylex.props(styles.row)} />}>
          <input type="hidden" name="locale" value={locale} />
          <Label htmlFor={`reviewer-assignee-${entryId}`}>
            Assigned reviewer
          </Label>
          <Select
            name="assignee"
            value={assignee}
            onValueChange={handleAssigneeChange}
          >
            <SelectTrigger id={`reviewer-assignee-${entryId}`}>
              <SelectValue>{selectedLabel}</SelectValue>
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="">Unassigned</SelectItem>
              {staff.map((person) => (
                <SelectItem key={person.subject} value={person.subject}>
                  {person.name
                    ? `${person.name} (${person.email})`
                    : person.email}
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
          <Button
            type="submit"
            size="sm"
            variant="outline"
            disabled={processing}
          >
            Assign
          </Button>
        </Box>
      )}
    </Form>
  )
}

export function EditorialCommentRow({
  base,
  entryId,
  locale,
  comment,
}: {
  base: string
  entryId: string
  locale: string
  comment: EditorialComment
}) {
  return (
    <Box render={<div {...stylex.props(styles.comment)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.row)} />}>
          <strong>{comment.author}</strong>
          <Badge variant={comment.resolved ? "outline" : "secondary"}>
            {comment.resolved ? "Resolved" : "Open"}
          </Badge>
          <Text size="small" tone="muted">
            {comment.createdAt}
          </Text>
        </Box>
        <Text size="small">{comment.body}</Text>
      </Stack>
      <Form action={`${base}/${entryId}/comments/${comment.id}`} method="patch">
        {({ processing }) => (
          <>
            <input
              type="hidden"
              name="resolved"
              value={comment.resolved ? "false" : "true"}
            />
            <input type="hidden" name="locale" value={locale} />
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={processing}
            >
              {comment.resolved ? "Reopen" : "Resolve"}
            </Button>
          </>
        )}
      </Form>
    </Box>
  )
}

export function EditorialWorkflowPanel({
  base,
  entryId,
  currentLocale,
  review,
  comments,
  workflow,
  stages,
  assignableStaff,
}: {
  base: string
  entryId: string
  currentLocale: string
  review: EditorialReview
  comments: EditorialComment[]
  workflow?: ReviewWorkflow | null
  stages?: ReviewStage[]
  assignableStaff?: StaffAssignee[]
}) {
  const {
    props: { menuPublishContent, menuManageCMS },
  } = usePage<{ menuPublishContent?: boolean; menuManageCMS: boolean }>()

  const canApprove = menuPublishContent ?? menuManageCMS
  const reviewAction = `${base}/${entryId}/review`
  const activeStages = stages && stages.length > 0 ? stages : fallbackStages
  const requiredGate = workflow?.requiredPublishStage ?? ""

  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.row)} />}>
          <Heading render={<h2>Review and notes</h2>} />
          <Badge
            variant={
              review.stage === (requiredGate || "approved")
                ? "default"
                : "secondary"
            }
          >
            {stageLabel(review.stage, activeStages)}
          </Badge>
          {workflow && <Badge variant="outline">{workflow.name}</Badge>}
        </Box>
        {requiredGate && review.stage !== requiredGate && (
          <Text size="small" tone="muted">
            Publish requires stage: {stageLabel(requiredGate, activeStages)}.
          </Text>
        )}
        <Box render={<div {...stylex.props(styles.row)} />}>
          {activeStages.map((stage) => {
            if (stage.key === review.stage) return null

            if (stage.requirePublishRight && !canApprove) return null

            return (
              <WorkflowStageButton
                key={stage.key}
                action={reviewAction}
                locale={currentLocale}
                stage={stage.key}
                label={stage.name}
                variant={
                  stage.key === (requiredGate || "approved")
                    ? "default"
                    : "outline"
                }
              />
            )
          })}
        </Box>
        {assignableStaff && assignableStaff.length > 0 && (
          <ReviewerAssignmentForm
            key={`${entryId}-${currentLocale}-${review.assignee ?? ""}`}
            action={`${base}/${entryId}/assignee`}
            entryId={entryId}
            locale={currentLocale}
            currentAssignee={review.assignee ?? ""}
            staff={assignableStaff}
          />
        )}
        <Form action={`${base}/${entryId}/comments`} method="post">
          {({ processing }) => (
            <Stack>
              <input type="hidden" name="locale" value={currentLocale} />
              <Label htmlFor={`editorial-note-${entryId}`}>
                Add editorial note
              </Label>
              <Box render={<div {...stylex.props(styles.row)} />}>
                <Input
                  id={`editorial-note-${entryId}`}
                  name="body"
                  placeholder="Leave feedback or copy-edit instructions..."
                  required
                />
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Post note
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
        {comments.length > 0 && (
          <Stack>
            {comments.map((comment) => (
              <EditorialCommentRow
                key={comment.id}
                base={base}
                entryId={entryId}
                locale={currentLocale}
                comment={comment}
              />
            ))}
          </Stack>
        )}
      </Stack>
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
    padding: "1rem",
    minInlineSize: 0,
    overflowWrap: "anywhere",
  },
  comment: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 2.5)`,
  },
})
