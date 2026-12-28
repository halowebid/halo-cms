import { Head, Link } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { tokens } from "@/styles/tokens.stylex"

const sections = {
  overview: {
    href: "/dashboard",
    title: "Overview",
    description:
      "Your CMS is ready. Settings and Users are available in the workspace navigation.",
  },
  settings: {
    href: "/dashboard/settings",
    title: "Settings",
    description: "There are no editable settings in this dashboard yet.",
  },
  users: {
    href: "/dashboard/users",
    title: "Users",
    description:
      "User management is not available yet. No user records are shown here.",
  },
}

type Section = keyof typeof sections

interface DashboardProps {
  section: Section
  name: string
  menuSignedIn: boolean
}

export function Dashboard({ section, name, menuSignedIn }: DashboardProps) {
  const active = sections[section]

  return (
    <>
      <Head title={`${active.title} | ${name}`}>
        <meta name="robots" content="noindex, nofollow" />
      </Head>
      <Box render={<div {...stylex.props(styles.workspace)} />}>
        <Stack>
          <Box render={<header />}>
            <Stack>
              <Text variant="label">{name}</Text>
              <Box
                render={
                  <nav
                    aria-label="CMS workspace"
                    {...stylex.props(styles.navigation)}
                  />
                }
              >
                {Object.values(sections).map(({ href, title }) => (
                  <Button
                    key={href}
                    render={
                      <Link
                        aria-current={href === active.href ? "page" : undefined}
                        href={href}
                      />
                    }
                    variant={href === active.href ? "default" : "outline"}
                  >
                    {title}
                  </Button>
                ))}
              </Box>
            </Stack>
          </Box>
          <Box render={<main {...stylex.props(styles.panel)} />}>
            <Stack>
              <Heading
                render={
                  <h1 id="page-heading" tabIndex={-1}>
                    {active.title}
                  </h1>
                }
              />
              <Text tone="muted">{active.description}</Text>
            </Stack>
          </Box>
          <HStack>
            <Button render={<Link href="/" />} variant="outline">
              View site
            </Button>
            {menuSignedIn && (
              <Button render={<Link href="/account" />} variant="outline">
                Account
              </Button>
            )}
          </HStack>
        </Stack>
      </Box>
    </>
  )
}

export { Dashboard as default }

const styles = stylex.create({
  navigation: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    gridTemplateColumns: "repeat(auto-fit, minmax(min(100%, 7rem), 1fr))",
    maxInlineSize: "34rem",
  },
  workspace: {
    marginInline: "auto",
    maxInlineSize: "64rem",
    padding: "clamp(1rem, 5vw, 3rem)",
  },
  panel: {
    borderColor: tokens["--border"],
    borderRadius: "1rem",
    borderStyle: "solid",
    borderWidth: 1,
    padding: "clamp(1rem, 4vw, 2rem)",
  },
})
