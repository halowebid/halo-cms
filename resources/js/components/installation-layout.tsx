import type { ComponentProps, ReactNode } from "react"

import { Head } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import { Box } from "@/components/ui/box"
import { Heading } from "@/components/ui/heading"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"

interface LayoutProps {
  children: ReactNode
  description: string
  step?: "database" | "authentication"
  title: string
}

export function InstallationLayout({
  children,
  description,
  step,
  title,
}: LayoutProps) {
  return (
    <>
      <Head title={`${title} | halo-cms`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <Box render={<main {...stylex.props(styles.page)} />}>
        <Stack>
          <Text variant="label">halo-cms</Text>
          {step && (
            <Box render={<nav aria-label="Installation progress" />}>
              <Box render={<ol />}>
                <Box
                  render={
                    <li
                      aria-current={step === "database" ? "step" : undefined}
                    />
                  }
                >
                  <Text tone="muted">
                    1.{" "}
                    {step === "authentication" ? "Database ready" : "Database"}
                  </Text>
                </Box>
                <Box
                  render={
                    <li
                      aria-current={
                        step === "authentication" ? "step" : undefined
                      }
                    />
                  }
                >
                  <Text tone="muted">2. Authentication</Text>
                </Box>
              </Box>
            </Box>
          )}
          <Heading
            render={
              <h1 id="page-heading" tabIndex={-1}>
                {title}
              </h1>
            }
          />
          <Text tone="muted">{description}</Text>
          {children}
        </Stack>
      </Box>
    </>
  )
}

interface InstallationFieldProps extends ComponentProps<typeof Input> {
  name: string
  label: string
  error?: string
}

export function InstallationField({
  name,
  label,
  error,
  ...input
}: InstallationFieldProps) {
  return (
    <Stack>
      <Label htmlFor={name}>{label}</Label>
      <Input
        {...input}
        aria-describedby={error ? `${name}-error` : undefined}
        aria-invalid={error ? true : undefined}
        id={name}
        name={name}
      />
      {error && (
        <Text id={`${name}-error`} role="alert" tone="destructive">
          {error}
        </Text>
      )}
    </Stack>
  )
}

export function focusInvalidInstallationField() {
  requestAnimationFrame(() => {
    document
      .querySelector<HTMLInputElement>('form [aria-invalid="true"]')
      ?.focus()
  })
}

const styles = stylex.create({
  page: {
    marginInline: "auto",
    maxInlineSize: "36rem",
    padding: "clamp(1rem, 5vw, 3rem)",
  },
})
