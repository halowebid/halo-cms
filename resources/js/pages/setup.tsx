import { Form, Link } from "@inertiajs/react"
import { useState } from "react"

import {
  focusInvalidInstallationField,
  InstallationField,
  InstallationLayout,
} from "@/components/installation-layout"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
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

type AuthMode = "on" | "oidc" | "off"

type SetupProps =
  | {
      step: "database"
      message?: string
      canPrepare: boolean
      upgrade: boolean
    }
  | {
      step: "authentication"
      defaultMode: AuthMode
      oidcAvailable: boolean
      locked: boolean
    }

const authModes = [
  { label: "Laravel email and password", value: "on" },
  { label: "Yopem Accounts (OIDC)", value: "oidc" },
  { label: "No authentication", value: "off" },
] satisfies { label: string; value: AuthMode }[]

export function DatabaseStep({
  canPrepare,
  message,
  upgrade,
}: Extract<SetupProps, { step: "database" }>) {
  return (
    <InstallationLayout
      description="Halo CMS uses the database in DATABASE_URL. Enter your setup token to apply pending migrations."
      step="database"
      title="Prepare the database"
    >
      {message && (
        <Text role="alert" tone="destructive">
          {message}
        </Text>
      )}
      {canPrepare ? (
        <Form action="/setup/database" method="post">
          {({ processing }) => (
            <Stack>
              <InstallationField
                autoComplete="off"
                label="Setup token"
                maxLength={256}
                name="setup_token"
                required
                type="password"
              />
              {upgrade && (
                <Stack>
                  <Text>Back up the database before you upgrade Halo CMS.</Text>
                  <Label>
                    <Checkbox name="backup_confirmed" required />
                    I completed the database backup.
                  </Label>
                </Stack>
              )}
              <HStack>
                <Button disabled={processing} type="submit">
                  {processing ? "Preparing database…" : "Prepare database"}
                </Button>
              </HStack>
              <Text size="small" tone="muted">
                Keep the token for the authentication step.
              </Text>
            </Stack>
          )}
        </Form>
      ) : (
        <HStack>
          <Button render={<Link href="/setup/database" />} variant="outline">
            Check again
          </Button>
        </HStack>
      )}
    </InstallationLayout>
  )
}

export function AuthenticationStep({
  defaultMode,
  locked,
  oidcAvailable,
}: Extract<SetupProps, { step: "authentication" }>) {
  const [choice, setMode] = useState<AuthMode | null>(null)
  const mode = choice ?? defaultMode

  return (
    <InstallationLayout
      description="The database is ready. Choose how operators sign in. Setup keeps existing user records."
      step="authentication"
      title="Choose authentication"
    >
      {locked ? (
        <Text role="alert" tone="destructive">
          Set SETUP_TOKEN on the server to unlock setup.
        </Text>
      ) : (
        <Form
          action="/setup"
          method="post"
          onError={focusInvalidInstallationField}
        >
          {({ errors, processing }) => (
            <Stack>
              <InstallationField
                autoComplete="off"
                error={errors.setup_token}
                label="Setup token"
                maxLength={256}
                name="setup_token"
                required
                type="password"
              />
              <Stack>
                <Label id="authentication-mode">Authentication method</Label>
                <Select
                  items={authModes}
                  name="mode"
                  onValueChange={setMode}
                  value={mode}
                >
                  <SelectTrigger
                    aria-describedby="authentication-help"
                    aria-labelledby="authentication-mode"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectPopup>
                    {authModes.map(({ label, value }) => (
                      <SelectItem
                        disabled={value === "oidc" && !oidcAvailable}
                        key={value}
                        value={value}
                      >
                        {label}
                      </SelectItem>
                    ))}
                  </SelectPopup>
                </Select>
                <Text
                  id="authentication-help"
                  size="small"
                  tone={mode === "off" ? "destructive" : "muted"}
                >
                  {mode === "off"
                    ? "Use this mode only on a trusted network. Anyone who can reach the site can use it."
                    : mode === "oidc"
                      ? "The verified Accounts identity becomes the first admin."
                      : "Create one admin. There is no public registration."}
                </Text>
                {!oidcAvailable && (
                  <Text size="small" tone="muted">
                    Configure Accounts on the server to enable OIDC.
                  </Text>
                )}
              </Stack>
              {mode === "on" && (
                <Stack>
                  <Heading>First admin</Heading>
                  <InstallationField
                    autoComplete="name"
                    error={errors.name}
                    label="Name"
                    name="name"
                    required
                  />
                  <InstallationField
                    autoComplete="username"
                    error={errors.email}
                    label="New admin email"
                    name="email"
                    required
                    type="email"
                  />
                  <InstallationField
                    autoComplete="new-password"
                    error={errors.password}
                    label="Password (at least 12 characters)"
                    minLength={12}
                    name="password"
                    required
                    type="password"
                  />
                </Stack>
              )}
              <HStack>
                <Button disabled={processing} type="submit">
                  {processing
                    ? "Continuing…"
                    : mode === "oidc"
                      ? "Continue to Accounts"
                      : "Finish setup"}
                </Button>
              </HStack>
              <Text size="small" tone="muted">
                After setup, remove SETUP_TOKEN from the server environment.
              </Text>
            </Stack>
          )}
        </Form>
      )}
    </InstallationLayout>
  )
}

export function Setup(props: SetupProps) {
  return props.step === "database" ? (
    <DatabaseStep {...props} />
  ) : (
    <AuthenticationStep {...props} />
  )
}

export { Setup as default }
