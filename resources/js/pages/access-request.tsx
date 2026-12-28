import { Link } from "@inertiajs/react"

import { InstallationLayout } from "@/components/installation-layout"
import { Button } from "@/components/ui/button"
import { HStack } from "@/components/ui/hstack"
import { Text } from "@/components/ui/text"

export function AccessRequest({
  reference,
  revoked,
}: {
  reference: string
  revoked: boolean
}) {
  return (
    <InstallationLayout
      title={revoked ? "CMS access not granted" : "CMS access requested"}
      description="Share this reference with the CMS administrator. Sign in again after they grant access."
    >
      <Text>Request reference: {reference}</Text>
      <HStack>
        <Button render={<Link href="/auth/login" />}>Sign in again</Button>
        <Button render={<Link href="/" />} variant="outline">
          View site
        </Button>
      </HStack>
    </InstallationLayout>
  )
}

export { AccessRequest as default }
