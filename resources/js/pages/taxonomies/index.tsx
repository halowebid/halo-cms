import { Form } from "@inertiajs/react"

import { FormErrors } from "@/components/content-page"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { Workspace } from "@/layouts/workspace"

interface Term {
  id: string
  parentId: string
  name: string
  slug: string
  depth: number
}

interface Vocabulary {
  id: string
  key: string
  singular: string
  plural: string
  maxDepth: number
  terms: Term[]
}

export function TaxonomiesIndex({
  vocabularies,
}: {
  vocabularies: Vocabulary[]
}) {
  return (
    <Workspace title="Taxonomies">
      <Stack>
        <Text tone="muted">
          Create vocabularies and organize terms into branches.
        </Text>
        <Heading render={<h2>New vocabulary</h2>} />
        <Form action="/dashboard/taxonomies" method="post">
          {({ errors, processing }) => (
            <Stack>
              <FormErrors errors={errors} />
              <Label htmlFor="vocabulary-key">Key</Label>
              <Input id="vocabulary-key" name="key" required maxLength={64} />
              <Label htmlFor="vocabulary-singular">Singular label</Label>
              <Input
                id="vocabulary-singular"
                name="singular"
                required
                maxLength={120}
              />
              <Label htmlFor="vocabulary-plural">Plural label</Label>
              <Input
                id="vocabulary-plural"
                name="plural"
                required
                maxLength={120}
              />
              <Label htmlFor="vocabulary-depth">Maximum depth</Label>
              <Input
                id="vocabulary-depth"
                name="maxDepth"
                type="number"
                min={1}
                max={32}
                defaultValue={1}
                required
              />
              <Button type="submit" disabled={processing}>
                Create vocabulary
              </Button>
            </Stack>
          )}
        </Form>
        {vocabularies.length === 0 && <Text>No vocabularies yet.</Text>}
        {vocabularies.map((vocabulary) => (
          <Box key={vocabulary.id} render={<section />}>
            <Stack>
              <Heading render={<h2>{vocabulary.plural}</h2>} />
              <Text tone="muted">
                Key: {vocabulary.key}; maximum depth: {vocabulary.maxDepth}
              </Text>
              <TermForm vocabulary={vocabulary} />
              {vocabulary.terms.map((term) => (
                <Box key={term.id} render={<section />}>
                  <Heading render={<h3>{term.name}</h3>} />
                  <Text>
                    Slug: {term.slug};{" "}
                    {term.parentId
                      ? `Parent: ${vocabulary.terms.find((item) => item.id === term.parentId)?.name ?? "Unknown"}`
                      : "Root term"}
                  </Text>
                  {term.depth < vocabulary.maxDepth && (
                    <TermForm vocabulary={vocabulary} parent={term} />
                  )}
                </Box>
              ))}
            </Stack>
          </Box>
        ))}
      </Stack>
    </Workspace>
  )
}

export function TermForm({
  vocabulary,
  parent,
}: {
  vocabulary: Vocabulary
  parent?: Term
}) {
  const suffix = parent?.id ?? vocabulary.id

  return (
    <Form action={`/dashboard/taxonomies/${vocabulary.id}/terms`} method="post">
      {({ errors, processing }) => (
        <Stack>
          <FormErrors errors={errors} />
          {parent && <input type="hidden" name="parentId" value={parent.id} />}
          <Label htmlFor={`term-name-${suffix}`}>
            Name {parent ? `under ${parent.name}` : "for root term"}
          </Label>
          <Input
            id={`term-name-${suffix}`}
            name="name"
            required
            maxLength={160}
          />
          <Label htmlFor={`term-slug-${suffix}`}>Slug</Label>
          <Input
            id={`term-slug-${suffix}`}
            name="slug"
            required
            maxLength={120}
          />
          <Button type="submit" disabled={processing}>
            Add term
          </Button>
        </Stack>
      )}
    </Form>
  )
}

export { TaxonomiesIndex as default }
