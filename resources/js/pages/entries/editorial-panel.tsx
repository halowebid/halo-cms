import { Form, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { EditorialComment, EditorialReview } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { tokens } from "@/styles/tokens.stylex"

function stageLabel(stage: string): string {
  if (stage === "in_review") return "In review"

  if (stage === "approved") return "Approved"

  if (stage === "changes_requested") return "Changes requested"

  return "Draft"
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
}: {
  base: string
  entryId: string
  currentLocale: string
  review: EditorialReview
  comments: EditorialComment[]
}) {
  const {
    props: { menuPublishContent, menuManageCMS },
  } = usePage<{ menuPublishContent?: boolean; menuManageCMS: boolean }>()

  const canApprove = menuPublishContent ?? menuManageCMS
  const reviewAction = `${base}/${entryId}/review`

  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.row)} />}>
          <Heading render={<h2>Review and notes</h2>} />
          <Badge
            variant={review.stage === "approved" ? "default" : "secondary"}
          >
            {stageLabel(review.stage)}
          </Badge>
        </Box>
        <Box render={<div {...stylex.props(styles.row)} />}>
          {review.stage !== "in_review" && (
            <WorkflowStageButton
              action={reviewAction}
              locale={currentLocale}
              stage="in_review"
              label="Submit for review"
            />
          )}
          {canApprove && review.stage !== "approved" && (
            <WorkflowStageButton
              action={reviewAction}
              locale={currentLocale}
              stage="approved"
              label="Approve"
              variant="default"
            />
          )}
          {canApprove && review.stage !== "changes_requested" && (
            <WorkflowStageButton
              action={reviewAction}
              locale={currentLocale}
              stage="changes_requested"
              label="Request changes"
            />
          )}
        </Box>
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
