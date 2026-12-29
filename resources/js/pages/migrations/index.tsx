import { Form, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { WPMigrationSite } from "@/types/content"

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

export function WordPressMigrationsIndex({
  sites,
}: {
  sites: WPMigrationSite[]
}) {
  return (
    <Workspace title="WordPress migrations">
      <Stack>
        <Text tone="muted">
          Inspect WordPress WXR exports or JSON database snapshots, map post
          types and ACF fields visually, run dry-run previews, and execute
          idempotent imports.
        </Text>
        <NewMigrationSiteForm />
        <Box render={<section {...stylex.props(styles.card)} />}>
          <Stack>
            <Heading render={<h2>Migration sites</h2>} />
            {sites.length > 0 ? (
              <Stack>
                {sites.map((site) => (
                  <Box key={site.id} render={<div {...stylex.props(styles.row)} />}>
                    <Stack>
                      <HStack>
                        <Text variant="label">{site.name}</Text>
                        <Badge variant="secondary">{site.sourceKind}</Badge>
                        <Badge variant="outline">{site.status}</Badge>
                      </HStack>
                      <Text size="small" tone="muted">
                        Prefix: {site.prefix} · Timezone: {site.timezone}
                        {site.installation ? ` · ${site.installation}` : ""}
                      </Text>
                    </Stack>
                    <Button
                      size="sm"
                      variant="outline"
                      render={
                        <Link
                          href={`/dashboard/migrations/wordpress/${site.id}`}
                        />
                      }
                    >
                      Open mapper
                    </Button>
                  </Box>
                ))}
              </Stack>
            ) : (
              <Text tone="muted">
                No WordPress sources uploaded yet. Add a WXR XML export or JSON
                snapshot above to inspect its inventory.
              </Text>
            )}
          </Stack>
        </Box>
      </Stack>
    </Workspace>
  )
}

export function NewMigrationSiteForm() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Form
        action="/dashboard/migrations/wordpress"
        encType="multipart/form-data"
        errorBag="createMigration"
        method="post"
      >
        {({ errors, processing }) => (
          <Stack>
            <Heading render={<h2>Discover WordPress source</h2>} />
            {errors.form && (
              <Text role="alert" tone="destructive">
                {errors.form}
              </Text>
            )}
            <Box render={<div {...stylex.props(styles.grid)} />}>
              <Stack>
                <Label htmlFor="wp-site-name">Source name</Label>
                <Input
                  id="wp-site-name"
                  name="name"
                  placeholder="North Site 7"
                  maxLength={120}
                  required
                />
              </Stack>
              <Stack>
                <Label htmlFor="wp-source-file">
                  Upload WXR XML or JSON snapshot
                </Label>
                <Input
                  id="wp-source-file"
                  name="file"
                  type="file"
                  accept=".xml,.json,application/xml,text/xml,application/json"
                />
              </Stack>
            </Box>
            <Stack>
              <Label htmlFor="wp-source-text">
                Or paste WXR XML / snapshot JSON directly
              </Label>
              <Textarea
                id="wp-source-text"
                name="sourceText"
                rows={4}
                placeholder='Paste <?xml ...?> WXR export or {"installation": ...} snapshot JSON'
              />
            </Stack>
            <HStack>
              <Button type="submit" disabled={processing}>
                Inspect source inventory
              </Button>
            </HStack>
          </Stack>
        )}
      </Form>
    </Box>
  )
}

export { WordPressMigrationsIndex as default }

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
  grid: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 16rem), 1fr))",
    gap: `calc(${tokens["--spacing"]} * 3)`,
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
})
