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
      step: "site" | "authentication"
      appURL: string
      siteName: string
      siteLanguage: string
      siteTimezone: string
      defaultMode: AuthMode
      oidcAvailable: boolean
      locked: boolean
    }
  | { step: "complete"; siteName: string; needsSignIn: boolean }

const sensitiveFields = ["setup_token", "password", "password_confirmation"]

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
      <Text>
        {upgrade
          ? "Existing database detected. Back up your records before applying pending migrations."
          : "Use an empty database configured on the server. The wizard does not collect database credentials."}
      </Text>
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

type ConfigurationProps = Extract<
  SetupProps,
  { step: "site" | "authentication" }
>

export function SiteStep({
  appURL,
  locked,
  siteName,
  siteLanguage,
  siteTimezone,
}: ConfigurationProps) {
  return (
    <InstallationLayout
      description="The database is ready. Set the name, language, and time zone for your site."
      step="site"
      title="Set up your site"
    >
      {locked ? (
        <Text role="alert" tone="destructive">
          Set SETUP_TOKEN on the server to unlock setup.
        </Text>
      ) : (
        <Form
          action="/setup/site"
          method="post"
          onError={focusInvalidInstallationField}
        >
          {({ errors, processing }) => (
            <Stack>
              <InstallationField
                label="Site name"
                name="site_name"
                required
                maxLength={120}
                error={errors.site_name}
                defaultValue={siteName}
              />
              <InstallationField
                label="Public URL (read-only)"
                name="public_url"
                readOnly
                value={appURL}
              />
              <Text size="small" tone="muted">
                Change APP_URL on the server to change this address.
              </Text>
              <InstallationField
                label="Site language"
                name="site_language"
                required
                maxLength={35}
                pattern="[a-z]{2,3}(-[A-Za-z0-9]{2,8})*"
                error={errors.site_language}
                defaultValue={siteLanguage}
              />
              <Text size="small" tone="muted">
                Use a language code, such as en or id. This does not translate
                the dashboard.
              </Text>
              <InstallationField
                label="Site time zone"
                name="site_timezone"
                required
                maxLength={64}
                error={errors.site_timezone}
                defaultValue={siteTimezone}
              />
              <Text size="small" tone="muted">
                Use UTC or an IANA time zone, such as Asia/Jakarta.
              </Text>
              <HStack>
                <Button disabled={processing} type="submit">
                  Continue to authentication
                </Button>
              </HStack>
            </Stack>
          )}
        </Form>
      )}
    </InstallationLayout>
  )
}

export function AuthenticationStep({
  defaultMode,
  locked,
  oidcAvailable,
  siteName,
  siteLanguage,
  siteTimezone,
}: ConfigurationProps) {
  const [choice, setMode] = useState<AuthMode | null>(null)
  const mode = choice ?? defaultMode

  return (
    <InstallationLayout
      description="Choose how operators sign in. Setup keeps existing user records."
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
          resetOnError={sensitiveFields}
        >
          {({ errors, processing }) => (
            <Stack>
              <input type="hidden" name="site_name" value={siteName} />
              <input type="hidden" name="site_language" value={siteLanguage} />
              <input type="hidden" name="site_timezone" value={siteTimezone} />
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
                  <InstallationField
                    autoComplete="new-password"
                    error={errors.password_confirmation}
                    label="Confirm password"
                    name="password_confirmation"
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
              <HStack>
                <Button
                  type="button"
                  variant="outline"
                  render={<Link href="/setup?step=site" />}
                >
                  Back to site settings
                </Button>
              </HStack>
            </Stack>
          )}
        </Form>
      )}
    </InstallationLayout>
  )
}

export function Setup(props: SetupProps) {
  switch (props.step) {
    case "database":
      return <DatabaseStep {...props} />
    case "site":
      return <SiteStep {...props} />
    case "authentication":
      return <AuthenticationStep {...props} />
    case "complete":
      return (
        <InstallationLayout
          title="Setup complete"
          step="complete"
          description={`${props.siteName} is ready to use.`}
        >
          <Text>
            The database is ready and your site settings are saved. Remove
            SETUP_TOKEN from the server environment.
          </Text>
          <HStack>
            <Button
              render={
                <Link href={props.needsSignIn ? "/auth/login" : "/dashboard"} />
              }
            >
              {props.needsSignIn ? "Sign in to continue" : "Open dashboard"}
            </Button>
          </HStack>
        </InstallationLayout>
      )
  }
}

export { Setup as default }
