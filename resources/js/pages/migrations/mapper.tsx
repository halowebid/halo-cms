import type { ChangeEvent } from "react"

import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type {
  FieldMappingRule,
  InventoryPostType,
  MigrationInventory,
  MigrationMapping,
  PostType,
  TypeMappingRule,
} from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Stack } from "@/components/ui/stack"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

const transformOptions = [
  { value: "copy", label: "Copy value" },
  { value: "gutenberg_to_lexical", label: "Gutenberg -> Lexical" },
  { value: "slugify", label: "Slugify" },
  { value: "boolean", label: "Strict boolean" },
  { value: "integer", label: "Integer" },
  { value: "decimal", label: "Exact decimal" },
  { value: "acf_repeater", label: "ACF repeater" },
  { value: "relation_lookup", label: "Relation lookup" },
  { value: "custom_table_join", label: "Custom table join" },
]

export function VisualFieldMapper({
  siteId,
  inventory,
  initialMapping,
  postTypes,
}: {
  siteId: string
  inventory: MigrationInventory
  initialMapping: MigrationMapping
  postTypes: PostType[]
}) {
  const [types, setTypes] = useState<TypeMappingRule[]>(
    () => initialMapping.types,
  )

  const updateTypeRule = useEventCallback(
    (sourcePostType: string, nextRule: TypeMappingRule) => {
      setTypes((current) =>
        current.map((item) =>
          item.sourcePostType === sourcePostType ? nextRule : item,
        ),
      )
    },
  )

  const invByType = new Map(
    inventory.postTypes.map((item) => [item.postType, item]),
  )

  return (
    <Box render={<section {...stylex.props(styles.card)} />}>
      <Form
        action={`/dashboard/migrations/wordpress/${siteId}/mapping`}
        method="patch"
      >
        {({ errors, processing }) => (
          <Stack>
            <Heading render={<h2>Visual field mapper</h2>} />
            <Text size="small" tone="muted">
              Map each discovered WordPress post type and metadata key to a Halo
              CMS destination type and field transformation.
            </Text>
            {errors.form && (
              <Text role="alert" tone="destructive">
                {errors.form}
              </Text>
            )}
            <input
              type="hidden"
              name="mappingJson"
              value={JSON.stringify({ types })}
            />
            {types.map((rule) => (
              <TypeMappingCard
                key={rule.sourcePostType}
                inventoryType={invByType.get(rule.sourcePostType)}
                onUpdate={updateTypeRule}
                postTypes={postTypes}
                rule={rule}
              />
            ))}
            <HStack>
              <Button type="submit" variant="outline" disabled={processing}>
                Save mapping rules
              </Button>
            </HStack>
          </Stack>
        )}
      </Form>
    </Box>
  )
}

export function TypeMappingCard({
  rule,
  inventoryType,
  postTypes,
  onUpdate,
}: {
  rule: TypeMappingRule
  inventoryType?: InventoryPostType
  postTypes: PostType[]
  onUpdate: (sourcePostType: string, nextRule: TypeMappingRule) => void
}) {
  const targetType = postTypes.find((pt) => pt.id === rule.targetTypeId)

  const changeTargetType = useEventCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      onUpdate(rule.sourcePostType, {
        ...rule,
        targetTypeId: event.target.value,
        fields: [],
      })
    },
  )

  const addFieldRule = useEventCallback(() => {
    const firstDest = targetType?.fields[0]?.id ?? ""

    onUpdate(rule.sourcePostType, {
      ...rule,
      fields: [
        ...rule.fields,
        {
          sourcePath: "post.title",
          destinationFieldId: firstDest,
          transform: "copy",
        },
      ],
    })
  })

  const updateFieldRule = useEventCallback(
    (index: number, nextField: FieldMappingRule) => {
      onUpdate(rule.sourcePostType, {
        ...rule,
        fields: rule.fields.map((item, i) => (i === index ? nextField : item)),
      })
    },
  )

  const removeFieldRule = useEventCallback((index: number) => {
    onUpdate(rule.sourcePostType, {
      ...rule,
      fields: rule.fields.filter((_, i) => i !== index),
    })
  })

  return (
    <Box render={<div {...stylex.props(styles.block)} />}>
      <Stack>
        <HStack>
          <Heading render={<h3>WordPress type: {rule.sourcePostType}</h3>} />
          {inventoryType && (
            <Text size="small" tone="muted">
              ({inventoryType.count} items)
            </Text>
          )}
        </HStack>
        <Stack>
          <Label htmlFor={`target-type-${rule.sourcePostType}`}>
            Destination Halo CMS post type
          </Label>
          <select
            id={`target-type-${rule.sourcePostType}`}
            value={rule.targetTypeId}
            onChange={changeTargetType}
            {...stylex.props(styles.select)}
          >
            <option value="">Skip this WordPress post type</option>
            {postTypes.map((pt) => (
              <option key={pt.id} value={pt.id}>
                {pt.plural} ({pt.key})
              </option>
            ))}
          </select>
        </Stack>
        {targetType && (
          <Stack>
            {rule.fields.map((fr, index) => (
              <FieldMappingRow
                key={`${fr.destinationFieldId}:${fr.sourcePath}:${fr.transform}`}
                index={index}
                inventoryType={inventoryType}
                onRemove={removeFieldRule}
                onUpdate={updateFieldRule}
                rule={fr}
                sourcePostType={rule.sourcePostType}
                targetType={targetType}
              />
            ))}
            <HStack>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={addFieldRule}
              >
                Add field rule
              </Button>
            </HStack>
          </Stack>
        )}
      </Stack>
    </Box>
  )
}

export function FieldMappingRow({
  sourcePostType,
  index,
  rule,
  targetType,
  inventoryType,
  onUpdate,
  onRemove,
}: {
  sourcePostType: string
  index: number
  rule: FieldMappingRule
  targetType: PostType
  inventoryType?: InventoryPostType
  onUpdate: (index: number, nextField: FieldMappingRule) => void
  onRemove: (index: number) => void
}) {
  const listId = `wp-src-${sourcePostType}-${index}`

  const sourceSuggestions = [
    "post.title",
    "post.slug",
    "post.content",
    "post.excerpt",
    ...(inventoryType?.metaKeys.map((key) => `meta.${key}`) ?? []),
  ]

  const changeSource = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onUpdate(index, { ...rule, sourcePath: event.target.value })
    },
  )

  const changeTransform = useEventCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      onUpdate(index, { ...rule, transform: event.target.value })
    },
  )

  const changeDestination = useEventCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      onUpdate(index, { ...rule, destinationFieldId: event.target.value })
    },
  )

  const handleRemove = useEventCallback(() => onRemove(index))

  return (
    <Box render={<div {...stylex.props(styles.ruleRow)} />}>
      <Input
        aria-label={`Source path ${index + 1}`}
        list={listId}
        value={rule.sourcePath}
        onChange={changeSource}
      />
      <datalist id={listId}>
        {sourceSuggestions.map((path) => (
          <option key={path} value={path}>
            {path}
          </option>
        ))}
      </datalist>
      <select
        aria-label={`Transform ${index + 1}`}
        value={rule.transform}
        onChange={changeTransform}
        {...stylex.props(styles.select)}
      >
        {transformOptions.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
      <select
        aria-label={`Destination field ${index + 1}`}
        value={rule.destinationFieldId}
        onChange={changeDestination}
        {...stylex.props(styles.select)}
      >
        <option value="">Choose destination field</option>
        {targetType.fields.map((field) => (
          <option key={field.id} value={field.id}>
            {field.label} ({field.kind})
          </option>
        ))}
      </select>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        onClick={handleRemove}
      >
        Remove
      </Button>
    </Box>
  )
}

const styles = stylex.create({
  card: {
    backgroundColor: tokens["--card"],
    color: tokens["--card-foreground"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--card-border"],
    padding: "clamp(1rem,2vw,1.5rem)",
  },
  block: {
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    borderColor: tokens["--border"],
    padding: `calc(${tokens["--spacing"]} * 3)`,
  },
  ruleRow: {
    display: "grid",
    gridTemplateColumns:
      "minmax(0, 1fr) minmax(0, 11rem) minmax(0, 1fr) auto",
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "center",
  },
  select: {
    borderColor: tokens["--input"],
    borderRadius: tokens["--radius-sm"],
    borderStyle: "solid",
    borderWidth: 1,
    backgroundColor: tokens["--control-background"],
    color: tokens["--foreground"],
    padding: "0.45rem 0.65rem",
    fontSize: "0.875rem",
  },
})
