import { Form } from "@inertiajs/react"

import {
  focusInvalidInstallationField,
  InstallationField,
} from "@/components/installation-layout"
import { SiteLocaleFields } from "@/components/site-locale-fields"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

export interface SiteSettings {
  name: string
  language: string
  timezone: string
}

interface SiteSettingsFormProps {
  appURL: string
  site: SiteSettings
  status?: string
  canUpdate: boolean
}

export function SiteSettingsForm({
  appURL,
  site,
  status,
  canUpdate,
}: SiteSettingsFormProps) {
  return (
    <Form
      action="/dashboard/settings"
      method="post"
      onError={focusInvalidInstallationField}
    >
      {({ errors, processing }) => (
        <Stack>
          {status && <output>{status}</output>}
          <fieldset disabled={!canUpdate}>
            <InstallationField
              defaultValue={site.name}
              error={errors.site_name}
              label="Site name"
              maxLength={120}
              name="site_name"
              required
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
            <SiteLocaleFields
              language={site.language}
              languageError={errors.site_language}
              timezone={site.timezone}
              timezoneError={errors.site_timezone}
            />
          </fieldset>
          {canUpdate && (
            <HStack>
              <Button disabled={processing} type="submit">
                Save settings
              </Button>
            </HStack>
          )}
        </Stack>
      )}
    </Form>
  )
}
