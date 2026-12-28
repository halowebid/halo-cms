import { Form } from "@inertiajs/react"

import {
  focusInvalidInstallationField,
  InstallationField,
} from "@/components/installation-layout"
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
}

export function SiteSettingsForm({
  appURL,
  site,
  status,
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
          <InstallationField
            defaultValue={site.language}
            error={errors.site_language}
            label="Site language"
            maxLength={35}
            name="site_language"
            required
          />
          <Text size="small" tone="muted">
            Use a language code, such as en or id.
          </Text>
          <InstallationField
            defaultValue={site.timezone}
            error={errors.site_timezone}
            label="Site time zone"
            maxLength={64}
            name="site_timezone"
            required
          />
          <Text size="small" tone="muted">
            Use UTC or an IANA time zone, such as Asia/Jakarta.
          </Text>
          <HStack>
            <Button disabled={processing} type="submit">
              Save settings
            </Button>
          </HStack>
        </Stack>
      )}
    </Form>
  )
}
