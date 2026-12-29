import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { SiteRedirect } from "@/types/content"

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
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

export function RedirectsIndex({ redirects }: { redirects: SiteRedirect[] }) {
  return (
    <Workspace title="URL redirects">
      <Stack>
        <Text tone="muted">
          Preserve SEO equity and legacy WordPress permalinks with HTTP 301/302
          redirects. Active redirects run automatically when a visitor hits an
          unmatched path.
        </Text>
        <CreateRedirectPanel />
        {redirects.length === 0 ? (
          <Box render={<section {...stylex.props(styles.card)} />}>
            <Text tone="muted">No redirects configured yet.</Text>
          </Box>
        ) : (
          <Box render={<section {...stylex.props(styles.card)} />}>
            <Stack>
              <Heading render={<h2>Configured redirects</h2>} />
              {redirects.map((rule) => (
                <RedirectRow key={rule.id} rule={rule} />
              ))}
            </Stack>
          </Box>
        )}
      </Stack>
    </Workspace>
  )
}

export function CreateRedirectPanel() {
  const [statusCode, setStatusCode] = useState("301")

  const handleStatusChange = useEventCallback(
    (event: React.ChangeEvent<HTMLSelectElement>) => {
      setStatusCode(event.target.value)
    },
  )

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Add redirect</h2>} />
        <Form action="/dashboard/redirects" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="redir-source">Legacy source path</Label>
                  <Input
                    id="redir-source"
                    name="sourcePath"
                    placeholder="/2024/01/hello-world"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="redir-target">Target URL</Label>
                  <Input
                    id="redir-target"
                    name="targetUrl"
                    placeholder="/content/post/hello-world"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="redir-status">Status code</Label>
                  <select
                    id="redir-status"
                    name="statusCode"
                    value={statusCode}
                    onChange={handleStatusChange}
                    {...stylex.props(styles.select)}
                  >
                    <option value="301">301 Moved Permanently</option>
                    <option value="302">302 Found</option>
                    <option value="307">307 Temporary Redirect</option>
                    <option value="308">308 Permanent Redirect</option>
                  </select>
                </Stack>
              </Box>
              <Stack>
                <Label htmlFor="redir-notes">Notes (optional)</Label>
                <Input
                  id="redir-notes"
                  name="notes"
                  placeholder="WordPress permalink cutover"
                />
              </Stack>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Save redirect
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function RedirectRow({ rule }: { rule: SiteRedirect }) {
  return (
    <Box render={<div {...stylex.props(styles.row)} />}>
      <Stack>
        <HStack>
          <strong>{rule.sourcePath}</strong>
          <Text size="small" tone="muted">
            -&gt; {rule.targetUrl}
          </Text>
          <Badge variant="secondary">{rule.statusCode}</Badge>
          <Badge variant={rule.enabled ? "default" : "outline"}>
            {rule.enabled ? "Active" : "Paused"}
          </Badge>
          <Text size="small" tone="muted">
            {rule.hits} {rule.hits === 1 ? "hit" : "hits"}
          </Text>
        </HStack>
        {rule.notes && (
          <Text size="small" tone="muted">
            {rule.notes}
          </Text>
        )}
      </Stack>
      <HStack>
        <Form action={`/dashboard/redirects/${rule.id}`} method="patch">
          {({ processing }) => (
            <>
              <input
                type="hidden"
                name="enabled"
                value={rule.enabled ? "false" : "true"}
              />
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                {rule.enabled ? "Pause" : "Enable"}
              </Button>
            </>
          )}
        </Form>
        <Form action={`/dashboard/redirects/${rule.id}`} method="delete">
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
      </HStack>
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
    gridTemplateColumns: "repeat(auto-fit, minmax(12rem, 1fr))",
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 2.5)`,
    paddingInline: `calc(${tokens["--spacing"]} * 3)`,
  },
  select: {
    backgroundColor: tokens["--background"],
    borderColor: tokens["--input"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    color: tokens["--foreground"],
    fontFamily: tokens["--font-sans"],
    fontSize: "0.875rem",
    minBlockSize: "2.25rem",
    paddingInline: "0.625rem",
  },
})

export { RedirectsIndex as default }
