import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type {
  APIToken,
  DeliveryPolicy,
  DeliverySettings,
  Webhook,
} from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import {
  Select,
  SelectItem,
  SelectPopup,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

interface ActiveTypeSummary {
  id: string
  key: string
  plural: string
  fields: string[]
}

const audienceOptions = {
  content: "Content API",
  admin: "Admin / MCP API",
  transfer: "Transfer API",
}

const emptyPolicies: DeliveryPolicy[] = []

export function IntegrationsIndex({
  tokens: apiTokens,
  webhooks,
  createdToken,
  deliveryPolicies,
  deliverySettings,
  activeTypes,
}: {
  tokens: APIToken[]
  webhooks: Webhook[]
  createdToken?: string
  deliveryPolicies?: DeliveryPolicy[]
  deliverySettings?: DeliverySettings
  activeTypes?: ActiveTypeSummary[]
}) {
  return (
    <Workspace title="API and webhooks">
      <Stack>
        <Text tone="muted">
          Manage scoped API tokens, per-type delivery policies (REST v2,
          GraphQL, OpenAPI), and HMAC-SHA256 signed webhooks.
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
        {deliverySettings && (
          <DeliverySettingsPanel settings={deliverySettings} />
        )}
        {activeTypes && activeTypes.length > 0 && (
          <DeliveryPoliciesPanel
            activeTypes={activeTypes}
            policies={deliveryPolicies ?? emptyPolicies}
          />
        )}
        <CreateWebhookPanel />
        <WebhooksListPanel webhooks={webhooks} />
        <Box render={<section {...stylex.props(styles.card)} />}>
          <Stack>
            <Heading render={<h2>Content backup export</h2>} />
            <Text size="small" tone="muted">
              Download a full JSON snapshot of post types, menus, redirects, and
              entries.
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
  const [audience, setAudience] = useState("content")

  const handleAudienceChange = useEventCallback((value: string | null) => {
    setAudience(value ?? "content")
  })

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
                  <Label htmlFor="token-audience">Audience</Label>
                  <Select
                    items={audienceOptions}
                    name="audience"
                    value={audience}
                    onValueChange={handleAudienceChange}
                  >
                    <SelectTrigger id="token-audience">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectPopup>
                      <SelectItem value="content">Content API</SelectItem>
                      <SelectItem value="admin">Admin / MCP API</SelectItem>
                      <SelectItem value="transfer">Transfer API</SelectItem>
                    </SelectPopup>
                  </Select>
                </Stack>
                <Stack>
                  <Label htmlFor="token-scopes">Scopes (comma-separated)</Label>
                  <Input
                    id="token-scopes"
                    name="scopesCsv"
                    defaultValue="content:read,menus:read"
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="token-expires">
                    Expiration (RFC3339, optional)
                  </Label>
                  <Input
                    id="token-expires"
                    name="expiresAt"
                    placeholder="2027-01-01T00:00:00Z"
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

export function TokenRowActions({ token }: { token: APIToken }) {
  if (token.revoked) return null

  return (
    <HStack>
      <Form
        action={`/dashboard/integrations/tokens/${token.id}/regenerate`}
        method="post"
      >
        {({ processing }) => (
          <Button
            type="submit"
            size="sm"
            variant="outline"
            disabled={processing}
          >
            Regenerate
          </Button>
        )}
      </Form>
      <Form
        action={`/dashboard/integrations/tokens/${token.id}/revoke`}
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
    </HStack>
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
                  <Badge variant="secondary">{tok.audience ?? "content"}</Badge>
                  <Badge variant={tok.revoked ? "destructive" : "default"}>
                    {tok.revoked ? "Revoked" : "Active"}
                  </Badge>
                </HStack>
                <Text size="small" tone="muted">
                  Scopes: {tok.scopes.join(", ") || "custom grants"}
                  {tok.expiresAt ? ` · Expires: ${tok.expiresAt}` : ""}
                  {tok.lastUsedAt ? ` · Last used: ${tok.lastUsedAt}` : ""}
                </Text>
              </Stack>
              <TokenRowActions token={tok} />
            </Box>
          ))
        )}
      </Stack>
    </Box>
  )
}

export function DeliverySettingsPanel({
  settings,
}: {
  settings: DeliverySettings
}) {
  const [graphqlEnabled, setGraphqlEnabled] = useState(
    () => settings.graphqlEnabled,
  )

  const [openapiPublic, setOpenapiPublic] = useState(
    () => settings.openapiPublic,
  )

  const handleGraphqlChange = useEventCallback((checked: boolean) => {
    setGraphqlEnabled(checked)
  })

  const handleOpenapiChange = useEventCallback((checked: boolean) => {
    setOpenapiPublic(checked)
  })

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Delivery transports and limits</h2>} />
        <Form action="/dashboard/integrations/delivery-settings" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <HStack>
                <input
                  type="hidden"
                  name="graphqlEnabled"
                  value={graphqlEnabled ? "true" : "false"}
                />
                <Checkbox
                  id="del-graphql"
                  checked={graphqlEnabled}
                  onCheckedChange={handleGraphqlChange}
                />
                <Label htmlFor="del-graphql">
                  Enable /api/graphql endpoint
                </Label>
              </HStack>
              <HStack>
                <input
                  type="hidden"
                  name="openapiPublic"
                  value={openapiPublic ? "true" : "false"}
                />
                <Checkbox
                  id="del-openapi"
                  checked={openapiPublic}
                  onCheckedChange={handleOpenapiChange}
                />
                <Label htmlFor="del-openapi">
                  Expose public /api/openapi.json
                </Label>
              </HStack>
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="del-max-page">Max page size</Label>
                  <Input
                    id="del-max-page"
                    name="maxPageSize"
                    type="number"
                    defaultValue={String(settings.maxPageSize)}
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="del-max-depth">Max query depth</Label>
                  <Input
                    id="del-max-depth"
                    name="maxDepth"
                    type="number"
                    defaultValue={String(settings.maxDepth)}
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="del-max-cost">Max query cost</Label>
                  <Input
                    id="del-max-cost"
                    name="maxQueryCost"
                    type="number"
                    defaultValue={String(settings.maxQueryCost)}
                  />
                </Stack>
              </Box>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Save delivery settings
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function DeliveryPoliciesPanel({
  activeTypes,
  policies,
}: {
  activeTypes: ActiveTypeSummary[]
  policies: DeliveryPolicy[]
}) {
  const byType = new Map(policies.map((p) => [p.typeId, p]))

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Content type delivery policies</h2>} />
        <Text size="small" tone="muted">
          Types deny public delivery by default. Grant explicit read projections
          and mark private fields per type.
        </Text>
        {activeTypes.map((pt) => (
          <DeliveryPolicyRow
            key={pt.id}
            policy={byType.get(pt.id)}
            postType={pt}
          />
        ))}
      </Stack>
    </Box>
  )
}

export function DeliveryPolicyRow({
  postType,
  policy,
}: {
  postType: ActiveTypeSummary
  policy?: DeliveryPolicy
}) {
  const [publicRead, setPublicRead] = useState(
    () => policy?.publicRead ?? false,
  )

  const handlePublicChange = useEventCallback((checked: boolean) => {
    setPublicRead(checked)
  })

  return (
    <Box render={<div {...stylex.props(styles.row)} />}>
      <Form action="/dashboard/integrations/delivery-policies" method="post">
        {({ processing }) => (
          <Stack>
            <input type="hidden" name="typeId" value={postType.id} />
            <input
              type="hidden"
              name="publicRead"
              value={publicRead ? "true" : "false"}
            />
            <input
              type="hidden"
              name="apiVersion"
              value={String(policy?.apiVersion ?? 1)}
            />
            <HStack>
              <strong>{postType.plural}</strong>
              <Badge variant="outline">/api/v2/{postType.key}</Badge>
              <Checkbox
                id={`pol-pub-${postType.id}`}
                checked={publicRead}
                onCheckedChange={handlePublicChange}
              />
              <Label htmlFor={`pol-pub-${postType.id}`}>Public read</Label>
            </HStack>
            <Box render={<div {...stylex.props(styles.grid)} />}>
              <Stack>
                <Label htmlFor={`pol-allowed-${postType.id}`}>
                  Allowed fields
                </Label>
                <Input
                  id={`pol-allowed-${postType.id}`}
                  name="allowedFieldsCsv"
                  defaultValue={(policy?.allowedFields ?? postType.fields).join(
                    ",",
                  )}
                />
              </Stack>
              <Stack>
                <Label htmlFor={`pol-priv-${postType.id}`}>
                  Private fields
                </Label>
                <Input
                  id={`pol-priv-${postType.id}`}
                  name="privateFieldsCsv"
                  defaultValue={(policy?.privateFields ?? []).join(",")}
                />
              </Stack>
            </Box>
            <Box>
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Save policy
              </Button>
            </Box>
          </Stack>
        )}
      </Form>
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
                    defaultValue="content.published,content.unpublished,release.completed"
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
