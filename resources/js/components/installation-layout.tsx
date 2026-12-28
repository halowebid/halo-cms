import type { ComponentProps, ReactNode } from "react"

import { Head } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import {
  CheckIcon,
  DatabaseIcon,
  GlobeIcon,
  KeyRoundIcon,
  FlagIcon,
} from "lucide-react"

import { BrandLogo } from "@/components/brand-logo"
import { Box } from "@/components/ui/box"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { tokens } from "@/styles/tokens.stylex"

interface LayoutProps {
  children: ReactNode
  description: string
  step?: "database" | "site" | "authentication" | "complete"
  title: string
}

const installationSteps = [
  { id: "database", label: "Database", icon: DatabaseIcon },
  { id: "site", label: "Site settings", icon: GlobeIcon },
  { id: "authentication", label: "Authentication", icon: KeyRoundIcon },
  { id: "complete", label: "Finish", icon: FlagIcon },
]

export function InstallationLayout({
  children,
  description,
  step,
  title,
}: LayoutProps) {
  const current = installationSteps.findIndex(({ id }) => id === step)

  return (
    <>
      <Head title={`${title} | Halo CMS`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <Box render={<main {...stylex.props(styles.page)} />}>
        <Box
          render={
            <div {...stylex.props(styles.panel, step && styles.wizard)} />
          }
        >
          {step && (
            <Box render={<aside {...stylex.props(styles.rail)} />}>
              <HStack>
                <BrandLogo />
                <Text variant="label">Halo CMS</Text>
              </HStack>
              <Box render={<nav aria-label="Installation progress" />}>
                <Box render={<ol {...stylex.props(styles.steps)} />}>
                  {installationSteps.map(({ id, label, icon: Icon }, index) => {
                    const active = step === id
                    const done = index < current || step === "complete"

                    return (
                      <Box
                        key={id}
                        render={
                          <li
                            {...stylex.props(
                              styles.step,
                              active && styles.active,
                            )}
                            aria-current={active ? "step" : undefined}
                            aria-label={`${label}${done ? ", completed" : ""}`}
                          />
                        }
                      >
                        <Box
                          render={
                            <span
                              {...stylex.props(
                                styles.marker,
                                active && styles.selected,
                                done && styles.done,
                              )}
                            />
                          }
                        >
                          {done ? (
                            <CheckIcon aria-hidden size={16} />
                          ) : (
                            <Icon aria-hidden size={16} />
                          )}
                        </Box>
                        <Box
                          render={<div {...stylex.props(styles.stepLabel)} />}
                        >
                          <Text
                            size="small"
                            variant="label"

                            tone={active ? "default" : "muted"}
                          >
                            {label}
                          </Text>
                        </Box>
                      </Box>
                    )
                  })}
                </Box>
              </Box>
            </Box>
          )}
          <Box render={<section {...stylex.props(styles.content)} />}>
            <Stack>
              {step ? (
                <Text variant="eyebrow" tone="muted">
                  Step {current + 1} of {installationSteps.length}
                </Text>
              ) : (
                <BrandLogo />
              )}
              <Heading
                render={
                  <h1 id="page-heading" tabIndex={-1}>
                    {title}
                  </h1>
                }
              />
              <Text tone="muted">{description}</Text>
            </Stack>
            {children}
          </Box>
        </Box>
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
    display: "grid",
    alignItems: "center",
    justifyItems: "center",
    minBlockSize: "100svh",
    backgroundColor: tokens["--muted"],
    padding: "clamp(0.75rem, 4vw, 4rem)",
  },
  panel: {
    inlineSize: "100%",
    maxInlineSize: "32rem",
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    borderRadius: tokens["--radius-lg"],
    borderColor: tokens["--card-border"],
    borderStyle: "solid",
    borderWidth: 1,
    boxShadow: tokens["--shadow-lg"],
  },
  wizard: {
    display: "grid",
    maxInlineSize: "57rem",
    gridTemplateColumns: {
      default: "minmax(0,1fr)",
      "@media (min-width: 48rem)": "16rem minmax(0,1fr)",
    },
  },
  rail: {
    display: "flex",
    flexDirection: "column",
    padding: {
      default: "1.25rem",
      "@media (min-width: 48rem)": "2.25rem 1.5rem",
    },
    gap: { default: "1.25rem", "@media (min-width: 48rem)": "3rem" },
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: {
      default: "0 0 1px",
      "@media (min-width: 48rem)": "0 1px 0 0",
    },
  },
  steps: {
    display: "flex",
    flexDirection: { default: "row", "@media (min-width: 48rem)": "column" },
    justifyContent: "space-between",
    gap: "0.75rem",
    listStyle: "none",
    padding: 0,
    margin: 0,
  },
  step: {
    display: "flex",
    alignItems: "center",
    gap: "0.75rem",
    color: tokens["--muted-foreground"],
  },
  stepLabel: {
    display: { default: "none", "@media (min-width: 48rem)": "block" },
  },
  marker: {
    display: "grid",
    placeItems: "center",
    inlineSize: "2.125rem",
    blockSize: "2.125rem",
    borderRadius: tokens["--radius-full"],
    backgroundColor: tokens["--muted"],
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
  },
  active: { color: tokens["--foreground"] },
  selected: {
    color: tokens["--primary-foreground"],
    backgroundColor: tokens["--primary"],
    borderColor: tokens["--primary"],
  },
  done: {
    color: tokens["--info-foreground"],
    backgroundColor: tokens["--accent"],
    borderColor: tokens["--accent"],
  },
  content: {
    display: "flex",
    flexDirection: "column",
    padding: "clamp(1.25rem, 5vw, 3.5rem)",
    gap: "1.75rem",
    alignSelf: "center",
    overflowWrap: "anywhere",
  },
})
