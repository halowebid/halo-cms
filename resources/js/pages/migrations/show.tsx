import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type {
  MigrationInventory,
  WordPressMigrationReport,
  PostType,
  ReconciliationReport,
  WPMigrationRun,
  WPSiteDetail,
} from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

import { VisualFieldMapper } from "./mapper"
import { ReconciliationPanel } from "./reconcile-panel"

export function WordPressMigrationShow({
  detail,
  postTypes,
  reconciliation,
}: {
  detail: WPSiteDetail
  postTypes: PostType[]
  reconciliation?: ReconciliationReport
}) {
  const { site, inventory, mapping, lastReport, runs } = detail

  return (
    <Workspace title={`Migration: ${site.name}`}>
      <Stack>
        <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
          <Button
            size="sm"
            variant="outline"
            render={<Link href="/dashboard/migrations/wordpress" />}
          >
            All migration sites
          </Button>
          <Badge variant="secondary">{site.sourceKind}</Badge>
          <Badge variant="outline">{site.status}</Badge>
        </Box>
        <InventorySummaryPanel inventory={inventory} />
        <VisualFieldMapper
          initialMapping={mapping}
          inventory={inventory}
          postTypes={postTypes}
          siteId={site.id}
        />
        <MigrationExecutionBar siteId={site.id} report={lastReport} />
        <NavigationImport siteId={site.id} />
        {reconciliation && <ReconciliationPanel report={reconciliation} />}
        {lastReport && <MigrationReportPanel report={lastReport} />}
        {runs.length > 0 && <MigrationRunsPanel runs={runs} />}
      </Stack>
    </Workspace>
  )
}

export function InventorySummaryPanel({
  inventory,
}: {
  inventory: MigrationInventory
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Discovered inventory</h2>} />
        <Text size="small" tone="muted">
          Prefix: {inventory.prefix} · Timezone: {inventory.timezone} · Posts:{" "}
          {inventory.totalPosts} · Attachments: {inventory.attachmentCount}
        </Text>
        {inventory.warnings.map((warning) => (
          <Text key={warning} size="small" tone="destructive">
            {warning}
          </Text>
        ))}
        <Box render={<div {...stylex.props(styles.grid)} />}>
          {inventory.postTypes.map((pt) => (
            <Box
              key={pt.postType}
              render={<div {...stylex.props(styles.item)} />}
            >
              <Stack>
                <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
                  <Text variant="label">{pt.postType}</Text>
                  <Badge variant="secondary">{pt.count}</Badge>
                </Box>
                {pt.metaKeys.length > 0 && (
                  <Text size="small" tone="muted">
                    Meta: {pt.metaKeys.join(", ")}
                  </Text>
                )}
                {pt.blockTypes.length > 0 && (
                  <Text size="small" tone="muted">
                    Blocks: {pt.blockTypes.join(", ")}
                  </Text>
                )}
              </Stack>
            </Box>
          ))}
        </Box>
        {inventory.customTables.length > 0 && (
          <Stack>
            <Heading render={<h3>Custom tables</h3>} />
            {inventory.customTables.map((tbl) => (
              <Text key={tbl.name} size="small" tone="muted">
                {tbl.name} ({tbl.rows} rows): {tbl.columns.join(", ")}
              </Text>
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function MigrationExecutionBar({
  siteId,
  report,
}: {
  siteId: string
  report?: WordPressMigrationReport
}) {
  const paused = report?.mode === "paused"
  const preview = report?.mode === "dry_run"

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Preview and execute</h2>} />
        <Text size="small" tone="muted">
          {paused
            ? `Paused after ${report.totalRecords} records. Cancelling keeps saved drafts. Run a new preview before starting again.`
            : "Review the preview before importing drafts. Batches pause after 25 records. After importing drafts, the importer links related records in batches."}
        </Text>
        <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
          {!paused && (
            <Form
              action={`/dashboard/migrations/wordpress/${siteId}/preview`}
              method="post"
            >
              {({ processing }) => (
                <Button type="submit" variant="outline" disabled={processing}>
                  Run dry-run preview
                </Button>
              )}
            </Form>
          )}
          {(preview || paused) && report.planId && (
            <>
              <MigrationAction
                siteId={siteId}
                planId={report.planId}
                operation={paused ? "cancel" : ""}
                label={
                  paused
                    ? "Cancel remaining batches"
                    : report.errorCount > 0
                      ? "Approve and import valid records only"
                      : "Approve and import drafts"
                }
              />
              {(paused || report.totalRecords > 25) && (
                <MigrationAction
                  siteId={siteId}
                  planId={report.planId}
                  operation="batch"
                  label={
                    paused
                      ? "Import next batch"
                      : "Approve and import first batch"
                  }
                />
              )}
            </>
          )}
        </Box>
      </Stack>
    </Box>
  )
}

export function MigrationAction({
  siteId,
  planId,
  operation,
  label,
}: {
  siteId: string
  planId: string
  operation: "" | "batch" | "cancel"
  label: string
}) {
  return (
    <Form
      action={`/dashboard/migrations/wordpress/${siteId}/run`}
      method="post"
    >
      {({ processing, errors }) => (
        <Stack>
          <input type="hidden" name="planId" value={planId} />
          {operation && (
            <input type="hidden" name="operation" value={operation} />
          )}
          <Button
            type="submit"
            disabled={processing}
            variant={operation ? "outline" : "default"}
          >
            {label}
          </Button>
          {(errors.form || errors.planId || errors.operation) && (
            <Text role="alert" tone="destructive">
              {errors.form || errors.planId || errors.operation}
            </Text>
          )}
        </Stack>
      )}
    </Form>
  )
}

export function MigrationReportPanel({
  report,
}: {
  report: WordPressMigrationReport
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
          <Heading render={<h2>Latest report</h2>} />
          <Badge variant="secondary">{report.mode}</Badge>
        </Box>
        <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
          <Badge variant="outline">Total: {report.totalRecords}</Badge>
          <Badge variant="outline">Create: {report.createdCount}</Badge>
          <Badge variant="outline">Update: {report.updatedCount}</Badge>
          <Badge variant="outline">Skip: {report.skippedCount}</Badge>
          <Badge variant="outline">Errors: {report.errorCount}</Badge>
        </Box>
        <Stack>
          {report.joins?.map((join) => (
            <Text
              key={`${join.sourceType}:${join.table}:${join.column}`}
              size="small"
            >
              {join.sourceType} → {join.table}.{join.column}: {join.rootsBefore}{" "}
              roots before, {join.rootsAfter} after. Unmatched roots:{" "}
              {join.unmatched}. Maximum rows per root: {join.maxChildren}.
              Orphan rows: {join.orphans}. Duplicate keys: {join.duplicates}.
            </Text>
          ))}
          {report.records.map((rec) => (
            <Box
              key={`${rec.sourceType}-${rec.sourceId}-${rec.locale}`}
              render={<div {...stylex.props(styles.item)} />}
            >
              <Stack>
                <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
                  <Badge
                    variant={
                      rec.action === "error" || rec.action === "conflict"
                        ? "destructive"
                        : "secondary"
                    }
                  >
                    {rec.action}
                  </Badge>
                  {rec.pendingRelations && (
                    <Badge variant="outline">Links pending</Badge>
                  )}
                  <Text variant="label">{rec.title || `#${rec.sourceId}`}</Text>
                  <Text size="small" tone="muted">
                    {rec.sourceType} #{rec.sourceId}
                    {rec.locale ? ` (${rec.locale})` : ""} → {rec.targetTypeKey}
                  </Text>
                </Box>
                {rec.diagnostics.map((diag) => (
                  <Text key={diag} size="small" tone="muted">
                    {diag}
                  </Text>
                ))}
              </Stack>
            </Box>
          ))}
        </Stack>
      </Stack>
    </Box>
  )
}

export function MigrationRunsPanel({ runs }: { runs: WPMigrationRun[] }) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Run history</h2>} />
        {runs.map((run) => (
          <Text key={run.id} size="small" tone="muted">
            {run.createdAt} · {run.mode} ({run.status}) — created{" "}
            {run.createdCount}, updated {run.updatedCount}, skipped{" "}
            {run.skippedCount}, errors {run.errorCount}
          </Text>
        ))}
      </Stack>
    </Box>
  )
}

export { WordPressMigrationShow as default }

const styles = stylex.create({
  wrappingRow: {
    display: "flex",
    alignItems: "center",
    gap: "0.75rem",
    flexWrap: "wrap",
  },
  card: {
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
    padding: "clamp(1rem,2vw,1.5rem)",
  },
  grid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 16rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  item: {
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
})

export function NavigationImport({ siteId }: { siteId: string }) {
  return (
    <Form
      action={`/dashboard/migrations/wordpress/${siteId}/navigation`}
      method="post"
    >
      {({ errors, processing }) => (
        <Stack>
          <Heading render={<h2>Import a menu draft</h2>} />
          <Text>
            Paste one format. Use published document IDs from this WordPress
            site. Review the draft before publication.
          </Text>
          <FormErrors errors={errors} />
          <Label htmlFor="nav-key">New menu key</Label>
          <Input name="key" id="nav-key" required />
          <Label htmlFor="nav-name">Menu name</Label>
          <Input name="name" id="nav-name" required />
          <Label htmlFor="nav-location">Location (header or footer)</Label>
          <Input
            name="location"
            id="nav-location"
            required
            defaultValue="header"
          />
          <Label htmlFor="nav-classic">
            Classic menu JSON (array of title, type, objectId or URL)
          </Label>
          <Textarea id="nav-classic" name="classic" />
          <Label htmlFor="nav-blocks">Navigation block markup</Label>
          <Textarea id="nav-blocks" name="blocks" />
          <Button type="submit" disabled={processing}>
            Import draft
          </Button>
        </Stack>
      )}
    </Form>
  )
}
