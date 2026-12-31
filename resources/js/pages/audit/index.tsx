import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { AuditPage } from "@/types/content"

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
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

interface AuditFilters {
  actor?: string
  event?: string
  from?: string
  to?: string
}

function buildExportHref(filters: AuditFilters, cursor?: string): string {
  const params = new URLSearchParams()

  if (filters.actor) params.set("actor", filters.actor)

  if (filters.event) params.set("event", filters.event)

  if (filters.from) params.set("from", filters.from)

  if (filters.to) params.set("to", filters.to)

  if (cursor) params.set("cursor", cursor)

  const qs = params.toString()

  return qs.length > 0
    ? `/dashboard/audit/export.csv?${qs}`
    : "/dashboard/audit/export.csv"
}

export function AuditIndex({
  page,
  filters,
}: {
  page: AuditPage
  filters: AuditFilters
}) {
  const exportHref = buildExportHref(filters)

  const nextPageHref = page.nextCursor
    ? `/dashboard/audit?cursor=${encodeURIComponent(page.nextCursor)}`
    : ""

  return (
    <Workspace
      title="Audit log"
      actions={
        <Button
          size="sm"
          variant="outline"
          render={<a href={exportHref}>Export CSV</a>}
        />
      }
    >
      <Stack>
        <Text tone="muted">
          Filter administrative and editorial events by actor, event type, or
          date range, export formula-safe CSV parts with a stable cutoff, and
          manage audit retention independently of content history.
        </Text>
        <AuditFilterPanel filters={filters} />
        <Box render={<section {...stylex.props(styles.card)} />}>
          <Stack>
            <Box render={<div {...stylex.props(styles.headerRow)} />}>
              <Heading render={<h2>Events</h2>} />
              <Text size="small" tone="muted">
                Snapshot cutoff: {page.cutoff}
              </Text>
            </Box>
            {page.items.length === 0 ? (
              <Text size="small" tone="muted">
                No audit events matched the selected filters.
              </Text>
            ) : (
              <Stack>
                {page.items.map((item) => (
                  <Box
                    key={item.id}
                    render={<div {...stylex.props(styles.row)} />}
                  >
                    <Stack>
                      <HStack>
                        <Badge variant="outline">{item.event}</Badge>
                        <strong>{item.actor}</strong>
                        {item.resourceType && (
                          <Badge variant="secondary">
                            {item.resourceType}:{item.resourceId}
                          </Badge>
                        )}
                      </HStack>
                      <Text size="small" tone="muted">
                        {item.createdAt}
                        {item.details
                          ? ` · ${JSON.stringify(item.details)}`
                          : ""}
                      </Text>
                    </Stack>
                  </Box>
                ))}
              </Stack>
            )}
            {nextPageHref.length > 0 && (
              <Box>
                <Button
                  size="sm"
                  variant="outline"
                  render={<Link href={nextPageHref}>Next page</Link>}
                />
              </Box>
            )}
          </Stack>
        </Box>
        <AuditRetentionPanel />
      </Stack>
    </Workspace>
  )
}

export function AuditFilterPanel({ filters }: { filters: AuditFilters }) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Form action="/dashboard/audit" method="get">
        {({ processing }) => (
          <Stack>
            <Box render={<div {...stylex.props(styles.grid)} />}>
              <Stack>
                <Label htmlFor="audit-actor">Actor</Label>
                <Input
                  id="audit-actor"
                  name="actor"
                  defaultValue={filters.actor ?? ""}
                  placeholder="admin@example.com"
                />
              </Stack>
              <Stack>
                <Label htmlFor="audit-event">Event</Label>
                <Input
                  id="audit-event"
                  name="event"
                  defaultValue={filters.event ?? ""}
                  placeholder="entry.publish"
                />
              </Stack>
              <Stack>
                <Label htmlFor="audit-from">From (RFC3339)</Label>
                <Input
                  id="audit-from"
                  name="from"
                  defaultValue={filters.from ?? ""}
                  placeholder="2026-01-01T00:00:00Z"
                />
              </Stack>
              <Stack>
                <Label htmlFor="audit-to">To (RFC3339)</Label>
                <Input
                  id="audit-to"
                  name="to"
                  defaultValue={filters.to ?? ""}
                  placeholder="2026-12-31T23:59:59Z"
                />
              </Stack>
            </Box>
            <Box>
              <Button type="submit" size="sm" disabled={processing}>
                Apply filters
              </Button>
            </Box>
          </Stack>
        )}
      </Form>
    </Box>
  )
}

export function AuditRetentionPanel() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Independent audit retention</h2>} />
        <Text size="small" tone="muted">
          Prune audit rows older than the configured retention period without
          altering content revisions or published documents.
        </Text>
        <Form action="/dashboard/audit/prune" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <HStack>
                <Label htmlFor="audit-retention-days">Retention days</Label>
                <Input
                  id="audit-retention-days"
                  name="retentionDays"
                  type="number"
                  min={1}
                  max={3650}
                  defaultValue={90}
                />
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Prune expired audit entries
                </Button>
              </HStack>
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
  headerRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: "0.75rem",
  },
  grid: {
    display: "grid",
    gap: "0.75rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(12rem, 1fr))",
  },
  row: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    paddingBlock: "0.65rem",
    paddingInline: "0.85rem",
  },
})

export { AuditIndex as default }
