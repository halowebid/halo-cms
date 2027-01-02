import { Form, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { InstalledPlugin } from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Textarea } from "@/components/ui/textarea"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

const sampleManifest = JSON.stringify(
  {
    manifestVersion: 1,
    id: "property-card",
    name: "Property card",
    version: "1.0.0",
    sdk: "^1.0.0",
    capabilities: ["migration.convert", "content.read:property"],
  },
  null,
  2,
)

export function PluginsIndex({ plugins }: { plugins: InstalledPlugin[] }) {
  const {
    props: { adminPermissions, menuManageCMS },
  } = usePage<{ adminPermissions: string[]; menuManageCMS: boolean }>()

  return (
    <Workspace title="Plugins">
      <Stack>
        <Text tone="muted">
          Register reviewed JavaScript and compiled TypeScript plugin manifests,
          approve requested capabilities, and control isolated server worker
          activation. Native CMS workflows operate with all plugins disabled.
        </Text>
        {adminPermissions.includes("plugins.create") && <RegisterPluginPanel />}
        <InstalledPluginsPanel
          plugins={plugins}
          canUpdate={adminPermissions.includes("plugins.update")}
          canDelete={adminPermissions.includes("plugins.delete")}
          canApprove={menuManageCMS}
        />
      </Stack>
    </Workspace>
  )
}

export function RegisterPluginPanel() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Register plugin manifest</h2>} />
        <Text size="small" tone="muted">
          Paste a reviewed package manifest JSON. New or expanded capabilities
          stay pending until explicitly approved.
        </Text>
        <Form action="/dashboard/plugins" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Stack>
                <Label htmlFor="plugin-manifest-json">Manifest JSON</Label>
                <Textarea
                  id="plugin-manifest-json"
                  name="manifestJson"
                  rows={9}
                  defaultValue={sampleManifest}
                  required
                />
              </Stack>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Validate and register plugin
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function InstalledPluginsPanel({
  plugins,
  canUpdate,
  canDelete,
  canApprove,
}: {
  plugins: InstalledPlugin[]
  canUpdate: boolean
  canDelete: boolean
  canApprove: boolean
}) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Registered plugins</h2>} />
        {plugins.length === 0 ? (
          <Text size="small" tone="muted">
            No plugins registered yet.
          </Text>
        ) : (
          <Stack>
            {plugins.map((plugin) => (
              <PluginCard
                key={plugin.id}
                plugin={plugin}
                canUpdate={canUpdate}
                canDelete={canDelete}
                canApprove={canApprove}
              />
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function PluginCard({
  plugin,
  canUpdate,
  canDelete,
  canApprove,
}: {
  plugin: InstalledPlugin
  canUpdate: boolean
  canDelete: boolean
  canApprove: boolean
}) {
  const pendingCsv = plugin.pendingCapabilities.join(",")

  return (
    <Box render={<article {...stylex.props(styles.itemCard)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.headerRow)} />}>
          <Stack>
            <HStack>
              <strong>{plugin.name}</strong>
              <Badge variant="outline">{plugin.id}</Badge>
              <Badge variant="secondary">v{plugin.version}</Badge>
              <Badge variant="outline">SDK {plugin.sdkRange}</Badge>
              <Badge variant={plugin.enabled ? "success" : "secondary"}>
                {plugin.enabled ? "Enabled" : plugin.status}
              </Badge>
              {plugin.serverWorkerEnabled && (
                <Badge variant="info">Isolated worker</Badge>
              )}
            </HStack>
            <Text size="small" tone="muted">
              Installed by {plugin.installedBy}
              {plugin.updatedAt ? ` · Updated ${plugin.updatedAt}` : ""}
            </Text>
          </Stack>
          {canDelete && (
            <Form action={`/dashboard/plugins/${plugin.id}`} method="delete">
              {({ processing }) => (
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Uninstall
                </Button>
              )}
            </Form>
          )}
        </Box>

        {plugin.lastError && (
          <Text size="small" tone="destructive">
            Last error: {plugin.lastError}
          </Text>
        )}

        <Box render={<div {...stylex.props(styles.capGrid)} />}>
          <Stack>
            <Text variant="label" size="small">
              Approved capabilities
            </Text>
            <HStack>
              {plugin.approvedCapabilities.length > 0 ? (
                plugin.approvedCapabilities.map((cap) => (
                  <Badge key={cap} variant="success">
                    {cap}
                  </Badge>
                ))
              ) : (
                <Text size="small" tone="muted">
                  None approved yet
                </Text>
              )}
            </HStack>
          </Stack>
          <Stack>
            <Text variant="label" size="small">
              Pending capability review
            </Text>
            <HStack>
              {plugin.pendingCapabilities.length > 0 ? (
                plugin.pendingCapabilities.map((cap) => (
                  <Badge key={cap} variant="warning">
                    {cap}
                  </Badge>
                ))
              ) : (
                <Text size="small" tone="muted">
                  No pending requests
                </Text>
              )}
            </HStack>
          </Stack>
        </Box>

        {canApprove && plugin.pendingCapabilities.length > 0 && (
          <Form
            action={`/dashboard/plugins/${plugin.id}/capabilities`}
            method="post"
          >
            {({ errors, processing }) => (
              <Stack>
                <FormErrors errors={errors} />
                <HStack>
                  <Box render={<div {...stylex.props(styles.grow)} />}>
                    <Label htmlFor={`caps-${plugin.id}`}>
                      Approve capabilities (comma-separated)
                    </Label>
                    <Input
                      id={`caps-${plugin.id}`}
                      name="capabilitiesCsv"
                      defaultValue={pendingCsv}
                    />
                  </Box>
                  <Button type="submit" size="sm" disabled={processing}>
                    Approve capabilities
                  </Button>
                </HStack>
              </Stack>
            )}
          </Form>
        )}

        {canUpdate && (
          <Form action={`/dashboard/plugins/${plugin.id}`} method="patch">
            {({ errors, processing }) => (
              <Stack>
                <FormErrors errors={errors} />
                <HStack>
                  <Checkbox
                    id={`enable-${plugin.id}`}
                    name="enabled"
                    value="true"
                    defaultChecked={plugin.enabled}
                  />
                  <Label htmlFor={`enable-${plugin.id}`}>Plugin enabled</Label>
                  <Checkbox
                    id={`worker-${plugin.id}`}
                    name="serverWorkerEnabled"
                    value="true"
                    defaultChecked={plugin.serverWorkerEnabled}
                  />
                  <Label htmlFor={`worker-${plugin.id}`}>
                    Enable isolated Node worker
                  </Label>
                  <Button
                    type="submit"
                    size="sm"
                    variant="outline"
                    disabled={processing}
                  >
                    Save plugin state
                  </Button>
                </HStack>
              </Stack>
            )}
          </Form>
        )}
      </Stack>
    </Box>
  )
}

export { PluginsIndex as default }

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
  headerRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "flex-start",
    justifyContent: "space-between",
    gap: "0.75rem",
  },
  capGrid: {
    display: "grid",
    gap: "0.75rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(15rem, 1fr))",
  },
  grow: {
    flexGrow: 1,
  },
})
