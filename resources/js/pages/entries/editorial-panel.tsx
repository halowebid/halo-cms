import { Form, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { EditorialComment, EditorialReview } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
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
        <HStack>
          <strong>{comment.author}</strong>
          <Badge variant={comment.resolved ? "outline" : "secondary"}>
            {comment.resolved ? "Resolved" : "Open"}
          </Badge>
          <Text size="small" tone="muted">
            {comment.createdAt}
          </Text>
        </HStack>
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
        <HStack>
          <Heading render={<h2>Editorial workflow and notes</h2>} />
          <Badge
            variant={review.stage === "approved" ? "default" : "secondary"}
          >
            {stageLabel(review.stage)}
          </Badge>
        </HStack>
        <HStack>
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
        </HStack>
        <Form action={`${base}/${entryId}/comments`} method="post">
          {({ processing }) => (
            <Stack>
              <input type="hidden" name="locale" value={currentLocale} />
              <Label htmlFor={`editorial-note-${entryId}`}>
                Add editorial note
              </Label>
              <HStack>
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
              </HStack>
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
  panel: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1rem",
    maxInlineSize: "48rem",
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
