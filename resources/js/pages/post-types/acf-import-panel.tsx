import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import { FormErrors } from "@/components/content-page"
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

export interface ACFImportItem {
  sourceKey: string
  sourceName: string
  sourceType: string
  targetKey?: string
  targetKind?: string
  status: "native" | "converted" | "presentation" | "unsupported"
  comparison?: "added" | "changed" | "unchanged" | "missing" | "ambiguous"
  note?: string
}

function reportItemKey(item: ACFImportItem): string {
  for (const candidate of [
    item.sourceKey,
    item.targetKey,
    item.sourceName,
    item.sourceType,
  ]) {
    if (candidate && candidate.length > 0) return candidate
  }

  return "item"
}

export function SchemaImportPanel() {
  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h3>Import Halo CMS schema JSON</h3>} />
        <Text tone="muted" size="small">
          Paste a portable schema package exported from Halo CMS to load its
          fields into the designer without saving.
        </Text>
        <Form action="/dashboard/post-types/imports/schema" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Stack>
                <Label htmlFor="schema-json-input">Schema package JSON</Label>
                <Textarea
                  id="schema-json-input"
                  name="schemaJson"
                  placeholder='{"schemaVersion":1,"postType":{...}}'
                  aria-invalid={errors.schemaJson ? true : undefined}
                />
              </Stack>
              <Box>
                <Button type="submit" variant="outline" disabled={processing}>
                  Load schema JSON
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function ACFImportPanel({ report }: { report?: ACFImportItem[] }) {
  return (
    <Box render={<section {...stylex.props(styles.panel)} />}>
      <Stack>
        <Heading render={<h3>Import ACF field group JSON</h3>} />
        <Text tone="muted" size="small">
          Paste exported ACF or ACF PRO field-group JSON to preview native field
          mappings. Nothing is saved until you save the definition below.
        </Text>
        <Form action="/dashboard/post-types/imports/acf" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Stack>
                <Label htmlFor="acf-json-input">ACF field group JSON</Label>
                <Textarea
                  id="acf-json-input"
                  name="acfJson"
                  placeholder='[{"key":"group_1","title":"Property","fields":[]}]'
                  aria-invalid={errors.acfJson ? true : undefined}
                />
              </Stack>
              <Box>
                <Button type="submit" variant="outline" disabled={processing}>
                  Preview ACF import
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
        {report && report.length > 0 && (
          <Stack>
            <Heading render={<h4>Import compatibility report</h4>} />
            <Box render={<ul {...stylex.props(styles.list)} />}>
              {report.map((item) => (
                <Box
                  key={reportItemKey(item)}
                  render={<li {...stylex.props(styles.row)} />}
                >
                  <HStack>
                    <Text variant="label">
                      {item.sourceName || item.sourceKey || item.sourceType}
                    </Text>
                    <Badge variant="outline">{item.sourceType}</Badge>
                    <Badge
                      variant={
                        item.status === "unsupported"
                          ? "destructive"
                          : "secondary"
                      }
                    >
                      {item.status}
                    </Badge>
                    {item.comparison && (
                      <Badge variant="outline">{item.comparison}</Badge>
                    )}
                  </HStack>
                  {item.targetKey && (
                    <Text tone="muted" size="small">
                      Mapped to {item.targetKey} ({item.targetKind})
                    </Text>
                  )}
                  {item.note && (
                    <Text tone="muted" size="small">
                      {item.note}
                    </Text>
                  )}
                </Box>
              ))}
            </Box>
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  panel: {
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 4)`,
  },
  list: {
    listStyle: "none",
    padding: 0,
    margin: 0,
    display: "flex",
    flexDirection: "column",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  row: {
    borderWidth: 1,
    borderStyle: "solid",
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
    display: "flex",
    flexDirection: "column",
    gap: `calc(${tokens["--spacing"]} * 1)`,
  },
})
