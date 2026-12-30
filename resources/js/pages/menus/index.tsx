import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { nanoid } from "nanoid"
import { useState } from "react"

import type { MenuItem, SiteMenu } from "@/types/content"

import { FormErrors } from "@/components/content-page"
import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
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
import { useEventCallback } from "@/hooks/use-event-callback"
import { Workspace } from "@/layouts/workspace"
import { tokens } from "@/styles/tokens.stylex"

const locationOptions = { header: "Header", footer: "Footer", custom: "Custom" }

function emptyMenuItem(): MenuItem {
  return { id: nanoid(), label: "", url: "", openInNewTab: false }
}

export function MenusIndex({ menus }: { menus: SiteMenu[] }) {
  return (
    <Workspace title="Navigation menus">
      <Stack>
        <Text tone="muted">
          Build navigation menus for your public website header and footer.
          Saving an existing menu key updates its links in place.
        </Text>
        <MenuEditorForm />
        {menus.length === 0 ? (
          <Box render={<section {...stylex.props(styles.card)} />}>
            <Text tone="muted">
              No menus created yet. Add a primary header menu above.
            </Text>
          </Box>
        ) : (
          menus.map((menu) => <MenuCard key={menu.id} menu={menu} />)
        )}
      </Stack>
    </Workspace>
  )
}

export function MenuEditorForm({ initial }: { initial?: SiteMenu }) {
  const [items, setItems] = useState<MenuItem[]>(() =>
    initial && initial.items.length > 0 ? initial.items : [emptyMenuItem()],
  )

  const [location, setLocation] = useState(initial?.location ?? "header")

  const handleLocationChange = useEventCallback((value: string | null) => {
    setLocation(value ?? "")
  })

  const addItem = useEventCallback(() => {
    setItems((prev) => [...prev, emptyMenuItem()])
  })

  const updateItem = useEventCallback(
    (id: string, field: "label" | "url", value: string) => {
      setItems((prev) =>
        prev.map((item) =>
          item.id === id ? { ...item, [field]: value } : item,
        ),
      )
    },
  )

  const removeItem = useEventCallback((id: string) => {
    setItems((prev) => prev.filter((item) => item.id !== id))
  })

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading
          render={<h2>{initial ? `Edit ${initial.name}` : "New menu"}</h2>}
        />
        <Form action="/dashboard/menus" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <input
                type="hidden"
                name="itemsJson"
                value={JSON.stringify(items)}
              />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor={`menu-key-${initial?.id ?? "new"}`}>
                    Menu key
                  </Label>
                  <Input
                    id={`menu-key-${initial?.id ?? "new"}`}
                    name="key"
                    defaultValue={initial?.key ?? ""}
                    placeholder="primary"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor={`menu-name-${initial?.id ?? "new"}`}>
                    Name
                  </Label>
                  <Input
                    id={`menu-name-${initial?.id ?? "new"}`}
                    name="name"
                    defaultValue={initial?.name ?? ""}
                    placeholder="Main Navigation"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor={`menu-loc-${initial?.id ?? "new"}`}>
                    Location
                  </Label>
                  <Select
                    items={locationOptions}
                    name="location"
                    value={location}
                    onValueChange={handleLocationChange}
                  >
                    <SelectTrigger id={`menu-loc-${initial?.id ?? "new"}`}>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectPopup>
                      <SelectItem value="header">Header</SelectItem>
                      <SelectItem value="footer">Footer</SelectItem>
                      <SelectItem value="custom">Custom</SelectItem>
                    </SelectPopup>
                  </Select>
                </Stack>
              </Box>
              <Stack>
                <Text size="small" variant="label">
                  Menu links
                </Text>
                {items.map((item) => (
                  <MenuItemRow
                    key={item.id}
                    item={item}
                    onUpdate={updateItem}
                    onRemove={removeItem}
                  />
                ))}
              </Stack>
              <HStack>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={addItem}
                >
                  Add link
                </Button>
                <Button type="submit" size="sm" disabled={processing}>
                  Save draft
                </Button>
              </HStack>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function MenuItemRow({
  item,
  onUpdate,
  onRemove,
}: {
  item: MenuItem
  onUpdate: (id: string, field: "label" | "url", value: string) => void
  onRemove: (id: string) => void
}) {
  const handleLabel = useEventCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      onUpdate(item.id, "label", event.target.value)
    },
  )

  const handleUrl = useEventCallback(
    (event: React.ChangeEvent<HTMLInputElement>) => {
      onUpdate(item.id, "url", event.target.value)
    },
  )

  const handleRemove = useEventCallback(() => {
    onRemove(item.id)
  })

  return (
    <Box render={<div {...stylex.props(styles.itemRow)} />}>
      <Input
        aria-label="Link label"
        placeholder="Blog"
        value={item.label}
        onChange={handleLabel}
      />
      <Input
        aria-label="Link URL"
        placeholder="/content/post"
        value={item.url}
        onChange={handleUrl}
      />
      <Button type="button" size="sm" variant="outline" onClick={handleRemove}>
        Remove
      </Button>
    </Box>
  )
}

export function MenuCard({ menu }: { menu: SiteMenu }) {
  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.headerRow)} />}>
          <HStack>
            <Heading render={<h2>{menu.name}</h2>} />
            <Badge variant="secondary">{menu.key}</Badge>
            <Badge variant="outline">{menu.location}</Badge>
          </HStack>
          <Form action={`/dashboard/menus/${menu.id}`} method="delete">
            {({ processing }) => (
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={processing}
              >
                Delete menu
              </Button>
            )}
          </Form>
        </Box>
        <Form action={`/dashboard/menus/${menu.id}/publish`} method="post">
          {({ processing, errors }) => (
            <Stack>
              <input type="hidden" name="revision" value={menu.revision} />
              <Label htmlFor={`publish-locale-${menu.id}`}>
                Locale (blank for default)
              </Label>
              <Input
                id={`publish-locale-${menu.id}`}
                name="locale"
                maxLength={64}
              />
              <FormErrors errors={errors} />
              <Button type="submit" disabled={processing}>
                Publish to {menu.location}
              </Button>
            </Stack>
          )}
        </Form>
        {menu.items.length === 0 ? (
          <Text size="small" tone="muted">
            No links in this menu.
          </Text>
        ) : (
          <Stack>
            {menu.items.map((item) => (
              <HStack key={item.id}>
                <strong>{item.label}</strong>
                <Text size="small" tone="muted">
                  {item.url}
                </Text>
              </HStack>
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

const styles = stylex.create({
  card: {
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: `calc(${tokens["--spacing"]} * 4)`,
    maxInlineSize: "64rem",
  },
  grid: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    gridTemplateColumns: "repeat(auto-fit, minmax(12rem, 1fr))",
  },
  itemRow: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    gridTemplateColumns: "1fr 1.5fr auto",
    alignItems: "center",
  },
  headerRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
})

export { MenusIndex as default }
