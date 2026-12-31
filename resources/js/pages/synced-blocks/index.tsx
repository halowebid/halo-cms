import { Form, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { SyncedBlock } from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

const defaultBlockPayload = JSON.stringify(
  {
    root: {
      type: "root",
      version: 1,
      children: [
        {
          type: "paragraph",
          version: 1,
          children: [
            {
              type: "text",
              version: 1,
              text: "Reusable editorial notice.",
            },
          ],
        },
      ],
    },
  },
  null,
  2,
)

export function SyncedBlocksIndex({ blocks }: { blocks: SyncedBlock[] }) {
  const {
    props: { menuPublishContent, menuManageCMS },
  } = usePage<{ menuPublishContent?: boolean; menuManageCMS?: boolean }>()

  const canPublish = menuPublishContent === true || menuManageCMS === true

  return (
    <Workspace title="Synchronized blocks">
      <Stack>
        <Text tone="muted">
          Author shared Lexical blocks with separate draft and published
          revisions. Editing a draft never mutates already-published parent
          pages until the block and parents are republished.
        </Text>
        <CreateSyncedBlockPanel />
        <SyncedBlocksListPanel blocks={blocks} canPublish={canPublish} />
      </Stack>
    </Workspace>
  )
}

export function CreateSyncedBlockPanel() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Create synchronized block</h2>} />
        <Form action="/dashboard/synced-blocks" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="synced-block-name">Block name</Label>
                  <Input
                    id="synced-block-name"
                    name="name"
                    placeholder="Legal disclaimer"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="synced-block-locale">Locale (optional)</Label>
                  <Input
                    id="synced-block-locale"
                    name="locale"
                    placeholder="en"
                  />
                </Stack>
              </Box>
              <Stack>
                <Label htmlFor="synced-block-payload">
                  Lexical JSON payload (page preset)
                </Label>
                <Textarea
                  id="synced-block-payload"
                  name="payloadJson"
                  rows={8}
                  defaultValue={defaultBlockPayload}
                  required
                />
              </Stack>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Create synchronized block
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function SyncedBlocksListPanel({
  blocks,
  canPublish,
}: {
  blocks: SyncedBlock[]
  canPublish: boolean
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Shared blocks</h2>} />
        {blocks.length === 0 ? (
          <Text size="small" tone="muted">
            No synchronized blocks created yet.
          </Text>
        ) : (
          <Stack>
            {blocks.map((block) => (
              <SyncedBlockCard
                key={block.id}
                block={block}
                canPublish={canPublish}
              />
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function SyncedBlockCard({
  block,
  canPublish,
}: {
  block: SyncedBlock
  canPublish: boolean
}) {
  const isUpToDate =
    Boolean(block.publishedRevision) &&
    block.publishedRevision === block.draftRevision

  const encodedDraft = JSON.stringify(block.draftPayload, null, 2)

  return (
    <Box render={<article {...stylex.props(styles.itemCard)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.headerRow)} />}>
          <Stack>
            <HStack>
              <strong>{block.name}</strong>
              <Badge variant="outline">{block.id}</Badge>
              {block.locale && (
                <Badge variant="secondary">{block.locale}</Badge>
              )}
              <Badge variant={isUpToDate ? "success" : "warning"}>
                {isUpToDate
                  ? "Published in sync"
                  : block.publishedRevision
                    ? "Draft ahead of published"
                    : "Unpublished draft"}
              </Badge>
            </HStack>
            <Text size="small" tone="muted">
              Draft rev: {block.draftRevision}
              {block.publishedRevision
                ? ` · Published rev: ${block.publishedRevision}`
                : " · Not yet published"}
            </Text>
          </Stack>
          {canPublish && !isUpToDate && (
            <Form
              action={`/dashboard/synced-blocks/${block.id}/publish`}
              method="post"
            >
              {({ processing }) => (
                <Button type="submit" size="sm" disabled={processing}>
                  Publish revision
                </Button>
              )}
            </Form>
          )}
        </Box>

        <Form action={`/dashboard/synced-blocks/${block.id}`} method="patch">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Stack>
                <Label htmlFor={`block-name-${block.id}`}>Name</Label>
                <Input
                  id={`block-name-${block.id}`}
                  name="name"
                  defaultValue={block.name}
                  required
                />
              </Stack>
              <Stack>
                <Label htmlFor={`block-payload-${block.id}`}>
                  Draft Lexical JSON
                </Label>
                <Textarea
                  id={`block-payload-${block.id}`}
                  name="payloadJson"
                  rows={6}
                  defaultValue={encodedDraft}
                  required
                />
              </Stack>
              <Box>
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Save draft revision
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  card: {
    backgroundColor: tokens["--card"],
    borderColor: tokens["--card-border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1.25rem",
  },
  itemCard: {
    backgroundColor: tokens["--control-background"],
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1rem",
  },
  grid: {
    display: "grid",
    gap: "0.75rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(14rem, 1fr))",
  },
  headerRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: "0.75rem",
  },
})

export { SyncedBlocksIndex as default }
