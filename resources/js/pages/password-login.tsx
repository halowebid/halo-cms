import { Form } from "@inertiajs/react"

import {
  focusInvalidInstallationField,
  InstallationField,
  InstallationLayout,
} from "@/components/installation-layout"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"

const resetAfterError = ["password"]

export function PasswordLogin() {
  return (
    <InstallationLayout
      description="Use the admin email and password you chose during setup."
      title="Sign in"
    >
      <Form
        action="/auth/login"
        method="post"
        onError={focusInvalidInstallationField}
        resetOnError={resetAfterError}
      >
        {({ errors, processing }) => (
          <Stack>
            <InstallationField
              autoComplete="username"
              error={errors.email}
              label="Email"
              name="email"
              required
              type="email"
            />
            <InstallationField
              autoComplete="current-password"
              error={errors.password}
              label="Password"
              name="password"
              required
              type="password"
            />
            <HStack>
              <Button disabled={processing} type="submit">
                {processing ? "Signing in…" : "Sign in"}
              </Button>
            </HStack>
          </Stack>
        )}
      </Form>
    </InstallationLayout>
  )
}

export { PasswordLogin as default }
