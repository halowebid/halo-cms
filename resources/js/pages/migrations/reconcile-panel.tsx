import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { ReconciliationReport } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { tokens } from "@/styles/tokens.stylex"

export function ReconciliationPanel({
  report,
}: {
  report: ReconciliationReport
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <HStack>
          <Heading render={<h2>Reconciliation and cutover readiness</h2>} />
          <Badge variant={report.readyForCutover ? "default" : "secondary"}>
            {report.readyForCutover ? "Ready for cutover" : "Action required"}
          </Badge>
        </HStack>
        <HStack>
          <Badge variant="outline">
            Source mapped: {report.sourceMappedCount}
          </Badge>
          <Badge variant="outline">
            Imported: {report.importedRecordCount}
          </Badge>
          <Badge variant="outline">
            Live docs: {report.existingDocumentCount}
          </Badge>
          <Badge variant="outline">
            Published: {report.publishedDocumentCount}
          </Badge>
          <Badge variant="outline">Missing: {report.missingCount}</Badge>
          <Badge variant="outline">Drift: {report.hashDriftCount}</Badge>
          <Badge variant="outline">
            Legacy 301s: {report.legacyRedirectsCreated}
          </Badge>
        </HStack>
        <Stack>
          {report.checks.map((check) => (
            <Box key={check.key} render={<div {...stylex.props(styles.item)} />}>
              <HStack>
                <Badge variant={check.passed ? "default" : "destructive"}>
                  {check.passed ? "Pass" : "Needs attention"}
                </Badge>
                <Text variant="label">{check.label}</Text>
                <Text size="small" tone="muted">
                  {check.detail}
                </Text>
              </HStack>
            </Box>
          ))}
        </Stack>
        <HStack>
          <Form
            action={`/dashboard/migrations/wordpress/${report.siteId}/redirects`}
            method="post"
          >
            {({ processing }) => (
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Generate legacy 301 redirects
              </Button>
            )}
          </Form>
          <Button
            size="sm"
            variant="outline"
            render={
              <a
                href={`/dashboard/migrations/wordpress/${report.siteId}/reconciliation.json`}
              >
                Download JSON audit report
              </a>
            }
          />
        </HStack>
        <IncrementalSyncForm siteId={report.siteId} />
      </Stack>
    </Box>
  )
}

export function IncrementalSyncForm({ siteId }: { siteId: string }) {
  return (
    <Box render={<div {...stylex.props(styles.syncBox)} />}>
      <Form
        action={`/dashboard/migrations/wordpress/${siteId}/sync`}
        method="post"
      >
        {({ errors, processing }) => (
          <Stack>
            <Heading render={<h3>Incremental snapshot sync</h3>} />
            <Text size="small" tone="muted">
              Refresh the source snapshot before final cutover while keeping
              your reviewed field mappings and record history intact.
            </Text>
            {errors.form && (
              <Text role="alert" tone="destructive">
                {errors.form}
              </Text>
            )}
            <Stack>
              <Label htmlFor={`sync-text-${siteId}`}>
                Updated WXR XML or JSON snapshot
              </Label>
              <Textarea
                id={`sync-text-${siteId}`}
                name="sourceText"
                rows={3}
                placeholder="Paste refreshed snapshot JSON or WXR XML..."
              />
            </Stack>
            <Box>
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Refresh source snapshot
              </Button>
            </Box>
          </Stack>
        )}
      </Form>
    </Box>
  )
}

const styles = stylex.create({
  card: {
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
    padding: "clamp(1rem,2vw,1.5rem)",
  },
  item: {
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: `calc(${tokens["--spacing"]} * 2.5)`,
  },
  syncBox: {
    borderTopColor: tokens["--border"],
    borderTopStyle: "solid",
    borderTopWidth: 1,
    paddingTop: `calc(${tokens["--spacing"]} * 3)`,
  },
})
