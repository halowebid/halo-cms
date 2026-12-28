import type { ReactNode } from "react"

import { Head, Link } from "@inertiajs/react"

import { StandalonePage } from "@/components/standalone-page"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

export function ContentPage({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  return (
    <>
      <Head title={`${title} | halo-cms`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <StandalonePage
        titleId="page-heading"
        actions={
          <Button render={<Link href="/dashboard" />} variant="outline">
            Dashboard
          </Button>
        }
      >
        <Stack>
          <Heading
            render={
              <h1 id="page-heading" tabIndex={-1}>
                {title}
              </h1>
            }
          />
          {children}
        </Stack>
      </StandalonePage>
    </>
  )
}

export function FormErrors({ errors }: { errors: Record<string, string> }) {
  const messages = Object.entries(errors)

  if (messages.length === 0) return null

  return (
    <Box role="alert">
      <Stack>
        {messages.map(([key, value]) => (
          <Text key={key} tone="destructive">
            {value}
          </Text>
        ))}
      </Stack>
    </Box>
  )
}
