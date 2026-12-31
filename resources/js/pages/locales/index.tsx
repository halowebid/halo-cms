import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import type { LocaleItem } from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

interface LocalesPageProps {
  locales: LocaleItem[]
  defaultLocale: string
}

export function LocalesIndex({ locales, defaultLocale }: LocalesPageProps) {
  return (
    <Workspace title="Locales">
      <Stack>
        <Text tone="muted">
          Manage content locales, switch the active default locale, and remove
          retired locales with default-locale protection.
          {defaultLocale ? ` Active default: ${defaultLocale}.` : ""}
        </Text>
        <CreateLocalePanel />
        <LocaleListPanel locales={locales} />
      </Stack>
    </Workspace>
  )
}

export function CreateLocalePanel() {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Add locale</h2>} />
        <Form action="/dashboard/locales" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="locale-code">Locale code (BCP-47)</Label>
                  <Input
                    id="locale-code"
                    name="code"
                    placeholder="fr"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="locale-name">Display name</Label>
                  <Input id="locale-name" name="name" placeholder="French" />
                </Stack>
              </Box>
              <Box>
                <Button type="submit" size="sm" disabled={processing}>
                  Add locale
                </Button>
              </Box>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function LocaleListPanel({ locales }: { locales: LocaleItem[] }) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>Configured locales</h2>} />
        {locales.length === 0 ? (
          <Text tone="muted">No locales registered yet.</Text>
        ) : (
          locales.map((locale) => (
            <LocaleRow key={locale.code} locale={locale} />
          ))
        )}
      </Stack>
    </Box>
  )
}

export function LocaleRow({ locale }: { locale: LocaleItem }) {
  return (
    <Box render={<div {...stylex.props(styles.row)} />}>
      <Stack>
        <HStack>
          <Text>{locale.name || locale.code}</Text>
          <Badge variant="outline">{locale.code}</Badge>
          {locale.isDefault ? <Badge>Default</Badge> : null}
        </HStack>
      </Stack>
      <HStack>
        {!locale.isDefault ? (
          <Form
            action={`/dashboard/locales/${encodeURIComponent(locale.code)}/default`}
            method="post"
          >
            <Button type="submit" size="sm" variant="outline">
              Set as default
            </Button>
          </Form>
        ) : null}
        {!locale.isDefault ? (
          <Form
            action={`/dashboard/locales/${encodeURIComponent(locale.code)}?confirm=true`}
            method="delete"
          >
            <Button type="submit" size="sm" variant="destructive">
              Remove locale
            </Button>
          </Form>
        ) : (
          <Text size="small" tone="muted">
            Switch default before removing
          </Text>
        )}
      </HStack>
    </Box>
  )
}

const styles = stylex.create({
  card: {
    backgroundColor: tokens["--card"],
    borderColor: tokens["--card-border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1.25rem",
  },
  grid: {
    display: "grid",
    gap: "0.75rem",
    gridTemplateColumns: "repeat(auto-fit, minmax(14rem, 1fr))",
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "space-between",
    alignItems: "center",
    gap: "0.75rem",
    paddingTop: "0.75rem",
    paddingBottom: "0.75rem",
    borderTopWidth: 1,
    borderTopStyle: "solid",
    borderTopColor: tokens["--border"],
  },
})

export { LocalesIndex as default }
