import { Form, usePage } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type { PostType, TaxonomyWithTerms, Term } from "@/types/content"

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

export function TaxonomiesIndex({
  taxonomies,
  postTypes,
}: {
  taxonomies: TaxonomyWithTerms[]
  postTypes: PostType[]
}) {
  const {
    props: { menuDesignTypes, menuManageCMS },
  } = usePage<{ menuDesignTypes?: boolean; menuManageCMS: boolean }>()

  const canDesign = menuDesignTypes ?? menuManageCMS

  return (
    <Workspace title="Taxonomies">
      <Stack>
        <Text tone="muted">
          Manage controlled vocabularies, hierarchical categories, flat tags,
          and term merges across your content types.
        </Text>
        {canDesign && <CreateTaxonomyPanel postTypes={postTypes} />}
        {taxonomies.length === 0 ? (
          <Box render={<section {...stylex.props(styles.card)} />}>
            <Text tone="muted">
              No taxonomies defined yet. Create Categories or Tags to organize
              entries.
            </Text>
          </Box>
        ) : (
          taxonomies.map((taxonomy) => (
            <TaxonomyCard
              key={taxonomy.id}
              taxonomy={taxonomy}
              canDesign={canDesign}
            />
          ))
        )}
      </Stack>
    </Workspace>
  )
}

export function CreateTaxonomyPanel({ postTypes }: { postTypes: PostType[] }) {
  const [hierarchical, setHierarchical] = useState(false)

  const toggleHierarchical = useEventCallback(() => {
    setHierarchical((prev) => !prev)
  })

  const availableKeys = postTypes.map((pt) => pt.key).join(", ")

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Heading render={<h2>New taxonomy</h2>} />
        <Form action="/dashboard/taxonomies" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Box render={<div {...stylex.props(styles.grid)} />}>
                <Stack>
                  <Label htmlFor="tax-singular">Singular label</Label>
                  <Input
                    id="tax-singular"
                    name="singular"
                    placeholder="Category"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="tax-plural">Plural label</Label>
                  <Input
                    id="tax-plural"
                    name="plural"
                    placeholder="Categories"
                    required
                  />
                </Stack>
                <Stack>
                  <Label htmlFor="tax-key">Key (optional)</Label>
                  <Input id="tax-key" name="key" placeholder="category" />
                </Stack>
                <Stack>
                  <Label htmlFor="tax-route">Route base (optional)</Label>
                  <Input
                    id="tax-route"
                    name="routeBase"
                    placeholder="category"
                  />
                </Stack>
              </Box>
              <Stack>
                <Label htmlFor="tax-types">
                  Post type keys (comma-separated, blank for all)
                </Label>
                <Input
                  id="tax-types"
                  name="postTypesCsv"
                  placeholder={availableKeys || "post"}
                />
              </Stack>
              <input
                type="hidden"
                name="hierarchical"
                value={hierarchical ? "true" : "false"}
              />
              <HStack>
                <Button
                  type="button"
                  size="sm"
                  variant={hierarchical ? "secondary" : "outline"}
                  onClick={toggleHierarchical}
                >
                  {hierarchical
                    ? "Mode: Hierarchical (parent/child)"
                    : "Mode: Flat (tags)"}
                </Button>
                <Button type="submit" disabled={processing}>
                  Create taxonomy
                </Button>
              </HStack>
            </Stack>
          )}
        </Form>
      </Stack>
    </Box>
  )
}

export function TaxonomyCard({
  taxonomy,
  canDesign,
}: {
  taxonomy: TaxonomyWithTerms
  canDesign: boolean
}) {
  const byId = new Map(taxonomy.terms.map((term) => [term.id, term]))

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Stack>
        <Box render={<div {...stylex.props(styles.headerRow)} />}>
          <HStack>
            <Heading render={<h2>{taxonomy.plural}</h2>} />
            <Badge variant="secondary">{taxonomy.key}</Badge>
            <Badge variant="outline">
              {taxonomy.hierarchical ? "Hierarchical" : "Flat"}
            </Badge>
            <Badge variant="outline">
              {taxonomy.termCount} {taxonomy.termCount === 1 ? "term" : "terms"}
            </Badge>
          </HStack>
          {canDesign && (
            <Form
              action={`/dashboard/taxonomies/${taxonomy.id}`}
              method="delete"
            >
              {({ processing }) => (
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Remove taxonomy
                </Button>
              )}
            </Form>
          )}
        </Box>
        <CreateTermForm taxonomy={taxonomy} />
        {taxonomy.terms.length === 0 ? (
          <Text size="small" tone="muted">
            No terms in {taxonomy.plural} yet.
          </Text>
        ) : (
          <Stack>
            {taxonomy.terms.map((term) => (
              <TermRow
                key={term.id}
                taxonomyId={taxonomy.id}
                term={term}
                parentName={
                  term.parentId ? (byId.get(term.parentId)?.name ?? "") : ""
                }
                allTerms={taxonomy.terms}
              />
            ))}
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function CreateTermForm({ taxonomy }: { taxonomy: TaxonomyWithTerms }) {
  const [parentId, setParentId] = useState("")

  const parentOptions = [
    { value: "", label: "No parent (top-level)" },
    ...taxonomy.terms.map((item) => ({ value: item.id, label: item.name })),
  ]

  const handleParentChange = useEventCallback((value: string | null) => {
    setParentId(value ?? "")
  })

  return (
    <Form action={`/dashboard/taxonomies/${taxonomy.id}/terms`} method="post">
      {({ errors, processing }) => (
        <Stack>
          <FormErrors errors={errors} />
          <Box render={<div {...stylex.props(styles.termForm)} />}>
            <Stack>
              <Label htmlFor={`term-name-${taxonomy.id}`}>Term name</Label>
              <Input
                id={`term-name-${taxonomy.id}`}
                name="name"
                placeholder={`New ${taxonomy.singular.toLowerCase()}`}
                required
              />
            </Stack>
            <Stack>
              <Label htmlFor={`term-slug-${taxonomy.id}`}>
                Slug (optional)
              </Label>
              <Input
                id={`term-slug-${taxonomy.id}`}
                name="slug"
                placeholder="auto-from-name"
              />
            </Stack>
            {taxonomy.hierarchical && (
              <Stack>
                <Label htmlFor={`term-parent-${taxonomy.id}`}>Parent</Label>
                <Select
                  name="parentId"
                  value={parentId}
                  onValueChange={handleParentChange}
                >
                  <SelectTrigger id={`term-parent-${taxonomy.id}`}>
                    <SelectValue>
                      {parentOptions.find((item) => item.value === parentId)
                        ?.label ?? parentId}
                    </SelectValue>
                  </SelectTrigger>
                  <SelectPopup>
                    <SelectItem value="">No parent (top-level)</SelectItem>
                    {taxonomy.terms.map((item) => (
                      <SelectItem key={item.id} value={item.id}>
                        {item.name}
                      </SelectItem>
                    ))}
                  </SelectPopup>
                </Select>
              </Stack>
            )}
            <Box render={<div {...stylex.props(styles.submitWrap)} />}>
              <Button type="submit" size="sm" disabled={processing}>
                Add {taxonomy.singular.toLowerCase()}
              </Button>
            </Box>
          </Box>
        </Stack>
      )}
    </Form>
  )
}

export function TermRow({
  taxonomyId,
  term,
  parentName,
  allTerms,
}: {
  taxonomyId: string
  term: Term
  parentName: string
  allTerms: Term[]
}) {
  const mergeTargets = allTerms.filter((candidate) => candidate.id !== term.id)

  const mergeOptions = mergeTargets.map((candidate) => ({
    value: candidate.id,
    label: `Into ${candidate.name}`,
  }))

  const [targetId, setTargetId] = useState(() => mergeTargets[0]?.id ?? "")

  const handleTargetChange = useEventCallback((value: string | null) => {
    setTargetId(value ?? "")
  })

  return (
    <Box render={<div {...stylex.props(styles.termRow)} />}>
      <HStack>
        <strong>{term.name}</strong>
        <Badge variant="outline">/{term.slug}</Badge>
        {parentName && <Badge variant="secondary">Parent: {parentName}</Badge>}
        <Text size="small" tone="muted">
          {term.usageCount} {term.usageCount === 1 ? "entry" : "entries"}
        </Text>
      </HStack>
      <HStack>
        {mergeTargets.length > 0 && (
          <Form
            action={`/dashboard/taxonomies/${taxonomyId}/terms/${term.id}/merge`}
            method="post"
          >
            {({ processing }) => (
              <HStack>
                <Select
                  name="targetTermId"
                  value={targetId || mergeTargets[0]?.id || ""}
                  onValueChange={handleTargetChange}
                >
                  <SelectTrigger aria-label={`Merge ${term.name} into`}>
                    <SelectValue>
                      {
                        mergeOptions.find(
                          (item) =>
                            item.value ===
                            (targetId || mergeTargets[0]?.id || ""),
                        )?.label
                      }
                    </SelectValue>
                  </SelectTrigger>
                  <SelectPopup>
                    {mergeTargets.map((candidate) => (
                      <SelectItem key={candidate.id} value={candidate.id}>
                        Into {candidate.name}
                      </SelectItem>
                    ))}
                  </SelectPopup>
                </Select>
                <Button
                  type="submit"
                  size="sm"
                  variant="outline"
                  disabled={processing}
                >
                  Merge
                </Button>
              </HStack>
            )}
          </Form>
        )}
        <Form
          action={`/dashboard/taxonomies/${taxonomyId}/terms/${term.id}`}
          method="delete"
        >
          {({ processing }) => (
            <Button
              type="submit"
              size="sm"
              variant="outline"
              disabled={processing}
            >
              Remove
            </Button>
          )}
        </Form>
      </HStack>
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
  headerRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
  },
  termForm: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 2.5)`,
    gridTemplateColumns: "repeat(auto-fit, minmax(11rem, 1fr))",
    alignItems: "end",
  },
  submitWrap: {
    display: "flex",
    alignItems: "flex-end",
  },
  termRow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 2)`,
    paddingInline: `calc(${tokens["--spacing"]} * 3)`,
  },
})

export { TaxonomiesIndex as default }
