import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type {
  APIToken,
  DeliveryPolicy,
  DeliverySettings,
  EmailTemplate,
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
import { Textarea } from "@/components/ui/textarea"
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

const emptyTemplates: EmailTemplate[] = []

export function IntegrationsIndex({
  tokens: apiTokens,
  webhooks,
  emailTemplates,
  createdToken,
  deliveryPolicies,
  deliverySettings,
  activeTypes,
}: {
  tokens: APIToken[]
  webhooks: Webhook[]
  emailTemplates?: EmailTemplate[]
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
        {createdToken && <CreatedTokenBanner secret={createdToken} />}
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
        <EmailTemplatesPanel templates={emailTemplates ?? emptyTemplates} />
        <BackupPortabilityPanel />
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

export function CreatedTokenBanner({ secret }: { secret: string }) {
  const [dismissed, setDismissed] = useState(false)
  const [copyStatus, setCopyStatus] = useState("")

  const handleCopy = useEventCallback(async () => {
    try {
      await navigator.clipboard.writeText(secret)
      setCopyStatus("Copied to clipboard.")
    } catch {
      setCopyStatus("Clipboard unavailable. Copy the secret manually above.")
    }
  })

  const handleDismiss = useEventCallback(() => {
    setDismissed(true)
  })

  if (dismissed) return null

  return (
    <Box
      render={<section aria-live="polite" {...stylex.props(styles.banner)} />}
    >
      <Stack>
        <Heading render={<h2>Copy your new API token now</h2>} />
        <Text size="small" tone="muted">
          This secret token is shown once and stored only as a SHA-256 hash.
        </Text>
        <Box render={<pre {...stylex.props(styles.tokenBox)} />}>{secret}</Box>
        <HStack>
          <Button type="button" size="sm" onClick={handleCopy}>
            Copy secret
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={handleDismiss}
          >
            Done
          </Button>
          {copyStatus && (
            <Text size="small" tone="muted">
              {copyStatus}
            </Text>
          )}
        </HStack>
      </Stack>
    </Box>
  )
}

export function TokenRowActions({ token }: { token: APIToken }) {
  const [mode, setMode] = useState<
    "idle" | "edit" | "confirm-regenerate" | "confirm-revoke"
  >("idle")

  const openEdit = useEventCallback(() => {
    setMode((prev) => (prev === "edit" ? "idle" : "edit"))
  })

  const openRegenerate = useEventCallback(() => {
    setMode("confirm-regenerate")
  })

  const openRevoke = useEventCallback(() => {
    setMode("confirm-revoke")
  })

  const resetMode = useEventCallback(() => {
    setMode("idle")
  })

  if (token.revoked) return null

  return (
    <Stack>
      <HStack>
        <Button type="button" size="sm" variant="outline" onClick={openEdit}>
          {mode === "edit" ? "Close edit" : "Edit"}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={openRegenerate}
        >
          Regenerate
        </Button>
        <Button
          type="button"
          size="sm"
          variant="destructive"
          onClick={openRevoke}
        >
          Revoke
        </Button>
      </HStack>
      {mode === "edit" && <EditTokenForm token={token} onClose={resetMode} />}
      {mode === "confirm-regenerate" && (
        <Form
          action={`/dashboard/integrations/tokens/${token.id}/regenerate`}
          method="post"
          onSuccess={resetMode}
        >
          {({ processing }) => (
            <Stack>
              <Text size="small">
                Regenerate &ldquo;{token.name}&rdquo; ({token.tokenPrefix}...)?
                The current secret stops working immediately.
              </Text>
              <HStack>
                <Button type="submit" size="sm" disabled={processing}>
                  Confirm regenerate
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                  onClick={resetMode}
                >
                  Cancel
                </Button>
              </HStack>
            </Stack>
          )}
        </Form>
      )}
      {mode === "confirm-revoke" && (
        <Form
          action={`/dashboard/integrations/tokens/${token.id}/revoke`}
          method="post"
          onSuccess={resetMode}
        >
          {({ processing }) => (
            <Stack>
              <Text size="small">
                Revoke &ldquo;{token.name}&rdquo; ({token.tokenPrefix}...)? All
                requests using this token will fail immediately.
              </Text>
              <HStack>
                <Button
                  type="submit"
                  size="sm"
                  variant="destructive"
                  disabled={processing}
                >
                  Confirm revoke
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                  onClick={resetMode}
                >
                  Cancel
                </Button>
              </HStack>
            </Stack>
          )}
        </Form>
      )}
    </Stack>
  )
}

export function EditTokenForm({
  token,
  onClose,
}: {
  token: APIToken
  onClose: () => void
}) {
  const prefix = `edit-token-${token.id}`

  return (
    <Form
      action={`/dashboard/integrations/tokens/${token.id}`}
      errorBag={prefix}
      method="patch"
      onSuccess={onClose}
    >
      {({ errors, processing }) => (
        <Stack>
          <FormErrors errors={errors} />
          <Box render={<div {...stylex.props(styles.grid)} />}>
            <Stack>
              <Label htmlFor={`${prefix}-name`}>Name</Label>
              <Input
                id={`${prefix}-name`}
                name="name"
                defaultValue={token.name}
                required
              />
            </Stack>
            <Stack>
              <Label htmlFor={`${prefix}-scopes`}>
                Scopes (comma-separated)
              </Label>
              <Input
                id={`${prefix}-scopes`}
                name="scopesCsv"
                defaultValue={token.scopes.join(",")}
              />
            </Stack>
            <Stack>
              <Label htmlFor={`${prefix}-expires`}>Expiration (RFC3339)</Label>
              <Input
                id={`${prefix}-expires`}
                name="expiresAt"
                defaultValue={token.expiresAt ?? ""}
              />
            </Stack>
            <Stack>
              <Label htmlFor={`${prefix}-grants`}>
                Custom grants JSON (empty to clear)
              </Label>
              <Input
                id={`${prefix}-grants`}
                name="grantsJson"
                defaultValue={token.grants ? JSON.stringify(token.grants) : ""}
              />
            </Stack>
          </Box>
          <HStack>
            <Button type="submit" size="sm" disabled={processing}>
              Save token
            </Button>
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={processing}
              onClick={onClose}
            >
              Cancel
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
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
                  {tok.createdAt ? ` · Created: ${tok.createdAt}` : ""}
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

  const [recordApiHistory, setRecordApiHistory] = useState(
    () => settings.recordApiHistory,
  )

  const handleGraphqlChange = useEventCallback((checked: boolean) => {
    setGraphqlEnabled(checked)
  })

  const handleOpenapiChange = useEventCallback((checked: boolean) => {
    setOpenapiPublic(checked)
  })

  const handleRecordApiHistoryChange = useEventCallback((checked: boolean) => {
    setRecordApiHistory(checked)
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
              <HStack>
                <input
                  type="hidden"
                  name="recordApiHistory"
                  value={recordApiHistory ? "true" : "false"}
                />
                <Checkbox
                  id="del-api-history"
                  checked={recordApiHistory}
                  onCheckedChange={handleRecordApiHistoryChange}
                />
                <Label htmlFor="del-api-history">
                  Record revision history for REST API writes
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
                  <Label htmlFor="wh-types">
                    Content types (optional, comma-separated keys)
                  </Label>
                  <Input
                    id="wh-types"
                    name="typeKeysCsv"
                    placeholder="properties,articles"
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="wh-headers">
                    Custom headers JSON (optional)
                  </Label>
                  <Input
                    id="wh-headers"
                    name="headersJson"
                    placeholder='{"X-Environment":"staging"}'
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
                  {wh.typeKeys && wh.typeKeys.length > 0
                    ? ` · Types: ${wh.typeKeys.join(", ")}`
                    : ""}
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
        action={`/dashboard/integrations/webhooks/${webhook.id}/test`}
        method="post"
      >
        {({ processing }) => (
          <Button
            type="submit"
            size="sm"
            variant="outline"
            disabled={processing}
          >
            Send test
          </Button>
        )}
      </Form>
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

export function EmailTemplatesPanel({
  templates,
}: {
  templates: EmailTemplate[]
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Email templates</h2>} />
        <Text size="small" tone="muted">
          Configure reusable transactional email templates using{" "}
          {"{{variable}}"} placeholders. HTML output automatically escapes
          substituted values.
        </Text>
        <Form action="/dashboard/integrations/email-templates" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="tpl-key">Template key</Label>
                  <Input
                    id="tpl-key"
                    name="key"
                    placeholder="release.published"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="tpl-subject">Subject</Label>
                  <Input
                    id="tpl-subject"
                    name="subject"
                    placeholder="Release {{name}} published"
                    required
                  />
                </Stack>
              </Box>
              <Stack>
                <Label htmlFor="tpl-text">Plain-text body</Label>
                <Textarea
                  id="tpl-text"
                  name="textBody"
                  rows={3}
                  placeholder="Hello {{recipient}}, {{name}} is now live."
                  required
                />
              </Stack>
              <Stack>
                <Label htmlFor="tpl-html">HTML body (optional)</Label>
                <Textarea
                  id="tpl-html"
                  name="htmlBody"
                  rows={3}
                  placeholder="<p>Hello {{recipient}}, <strong>{{name}}</strong> is now live.</p>"
                />
              </Stack>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Save email template
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
        {templates.length > 0 && (
          <Stack>
            {templates.map((tpl) => (
              <Box key={tpl.key} render={<div {...stylex.props(styles.row)} />}>
                <Stack>
                  <HStack>
                    <strong>{tpl.key}</strong>
                    <Badge variant="outline">{tpl.subject}</Badge>
                  </HStack>
                  <Text size="small" tone="muted">
                    {tpl.textBody}
                  </Text>
                </Stack>
              </Box>
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function BackupPortabilityPanel() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Backup export and atomic restore</h2>} />
        <Text size="small" tone="muted">
          Download a scoped JSON snapshot or restore a portable version 1.0
          backup. Staff accounts, password hashes, and target API tokens are
          always preserved.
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
        <Form action="/dashboard/backups/restore" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Stack>
                <Label htmlFor="restore-stages">
                  Stages to restore (optional, comma-separated)
                </Label>
                <Input
                  id="restore-stages"
                  name="stagesCsv"
                  placeholder="schemas,content,menus,redirects"
                />
              </Stack>
              <Stack>
                <Label htmlFor="restore-bundle">Portable backup JSON</Label>
                <Textarea
                  id="restore-bundle"
                  name="bundleJson"
                  rows={5}
                  placeholder='{"version":"1.0","postTypes":[],"documents":[]}'
                  required
                />
              </Stack>
              <HStack>
                <Checkbox
                  id="restore-confirm"
                  name="confirmReplace"
                  value="true"
                />
                <Label htmlFor="restore-confirm">
                  Confirm replacing selected target stages (preserves staff
                  accounts and tokens)
                </Label>
              </HStack>
              <Box>
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Apply atomic restore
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
