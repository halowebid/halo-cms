import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { APIToken, Webhook } from "@/types/content"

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

export function IntegrationsIndex({
  tokens: apiTokens,
  webhooks,
  createdToken,
}: {
  tokens: APIToken[]
  webhooks: Webhook[]
  createdToken?: string
}) {
  return (
    <Workspace title="API and webhooks">
      <Stack>
        <Text tone="muted">
          Issue scoped read-only Bearer tokens for the Content REST API
          (/api/v1/*) and subscribe to HMAC-SHA256 signed publishing webhooks.
        </Text>
        {createdToken && (
          <Box
            render={
              <section aria-live="polite" {...stylex.props(styles.banner)} />
            }
          >
            <Stack>
              <Heading render={<h2>Copy your new API token now</h2>} />
              <Text size="small" tone="muted">
                This secret token is shown once and stored only as a SHA-256
                hash.
              </Text>
              <Box render={<pre {...stylex.props(styles.tokenBox)} />}>
                {createdToken}
              </Box>
            </Stack>
          </Box>
        )}
        <CreateTokenPanel />
        <TokensListPanel tokens={apiTokens} />
        <CreateWebhookPanel />
        <WebhooksListPanel webhooks={webhooks} />
        <Box render={<section {...stylex.props(styles.card)} />}>
          <Stack>
            <Heading render={<h2>Content backup export</h2>} />
            <Text size="small" tone="muted">
              Download a full JSON snapshot of post types, taxonomies, menus,
              redirects, and entries.
            </Text>
            <Box>
              <Button
                size="sm"
                variant="outline"
                render={
                  <a href="/dashboard/backups/export.json">
                    Download CMS JSON backup
                  </a>
                }
              />
            </Box>
          </Stack>
        </Box>
      </Stack>
    </Workspace>
  )
}

export function CreateTokenPanel() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Issue API token</h2>} />
        <Form action="/dashboard/integrations/tokens" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="token-name">Token name</Label>
                  <Input
                    id="token-name"
                    name="name"
                    placeholder="Frontend build pipeline"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="token-scopes">Scopes (comma-separated)</Label>
                  <Input
                    id="token-scopes"
                    name="scopesCsv"
                    defaultValue="content:read,taxonomies:read,menus:read"
                  />
                </Stack>
              </Box>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Create API token
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function TokensListPanel({ tokens: apiTokens }: { tokens: APIToken[] }) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>API tokens</h2>} />
        {apiTokens.length === 0 ? (
          <Text size="small" tone="muted">
            No API tokens issued yet.
          </Text>
        ) : (
          apiTokens.map((tok) => (
            <Box key={tok.id} render={<div {...stylex.props(styles.row)} />}>
              <Stack>
                <HStack>
                  <strong>{tok.name}</strong>
                  <Badge variant="outline">{tok.tokenPrefix}...</Badge>
                  <Badge variant={tok.revoked ? "destructive" : "default"}>
                    {tok.revoked ? "Revoked" : "Active"}
                  </Badge>
                </HStack>
                <Text size="small" tone="muted">
                  Scopes: {tok.scopes.join(", ")}
                  {tok.lastUsedAt ? ` · Last used: ${tok.lastUsedAt}` : ""}
                </Text>
              </Stack>
              {!tok.revoked && (
                <Form
                  action={`/dashboard/integrations/tokens/${tok.id}/revoke`}
                  method="post"
                >
                  {({ processing }) => (
                    <Button
                      type="submit"
                      size="sm"
                      variant="outline"
                      disabled={processing}
                    >
                      Revoke
                    </Button>
                  )}
                </Form>
              )}
            </Box>
          ))
        )}
      </Stack>
    </Box>
  )
}

export function CreateWebhookPanel() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Add webhook subscription</h2>} />
        <Form action="/dashboard/integrations/webhooks" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="wh-name">Webhook name</Label>
                  <Input
                    id="wh-name"
                    name="name"
                    placeholder="CDN Cache Purge"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="wh-url">Endpoint URL</Label>
                  <Input
                    id="wh-url"
                    name="url"
                    placeholder="https://hooks.example.com/halo"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="wh-events">Events (comma-separated)</Label>
                  <Input
                    id="wh-events"
                    name="eventsCsv"
                    defaultValue="content.published,content.unpublished"
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="wh-secret">
                    Signing secret (auto-generated if blank)
                  </Label>
                  <Input
                    id="wh-secret"
                    name="secret"
                    placeholder="Optional HMAC secret"
                  />
                </Stack>
              </Box>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Add webhook
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function WebhooksListPanel({ webhooks }: { webhooks: Webhook[] }) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Webhooks</h2>} />
        {webhooks.length === 0 ? (
          <Text size="small" tone="muted">
            No webhooks configured yet.
          </Text>
        ) : (
          webhooks.map((wh) => (
            <Box key={wh.id} render={<div {...stylex.props(styles.row)} />}>
              <Stack>
                <HStack>
                  <strong>{wh.name}</strong>
                  <Badge variant={wh.enabled ? "default" : "outline"}>
                    {wh.enabled ? "Enabled" : "Paused"}
                  </Badge>
                  {wh.lastStatus > 0 && (
                    <Badge variant="secondary">HTTP {wh.lastStatus}</Badge>
                  )}
                </HStack>
                <Text size="small" tone="muted">
                  {wh.url} · Events: {wh.events.join(", ")}
                </Text>
                {wh.lastError && (
                  <Text size="small" tone="destructive">
                    Last error: {wh.lastError}
                  </Text>
                )}
              </Stack>
              <HStack>
                <WebhookRowActions webhook={wh} />
              </HStack>
            </Box>
          ))
        )}
      </Stack>
    </Box>
  )
}

export function WebhookRowActions({ webhook }: { webhook: Webhook }) {
  return (
    <>
      <Form
        action={`/dashboard/integrations/webhooks/${webhook.id}`}
        method="patch"
      >
        {({ processing }) => (
          <>
            <input
              type="hidden"
              name="enabled"
              value={webhook.enabled ? "false" : "true"}
            />
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={processing}
            >
              {webhook.enabled ? "Pause" : "Enable"}
            </Button>
          </>
        )}
      </Form>
      <Form
        action={`/dashboard/integrations/webhooks/${webhook.id}`}
        method="delete"
      >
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
    </>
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
  banner: {
    backgroundColor: tokens["--muted"],
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 4)`,
    maxInlineSize: "64rem",
  },
  tokenBox: {
    backgroundColor: tokens["--background"],
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "0.75rem",
    fontSize: "0.875rem",
    overflowX: "auto",
  },
  grid: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    gridTemplateColumns: "repeat(auto-fit, minmax(14rem, 1fr))",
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
})

export { IntegrationsIndex as default }
