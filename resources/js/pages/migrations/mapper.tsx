import type { ChangeEvent } from "react"

import { Form } from "@inertiajs/react"
import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import type {
  FieldMappingRule,
  InventoryPostType,
  InventoryTable,
  MigrationInventory,
  MigrationMapping,
  PostType,
  TypeMappingRule,
} from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Heading } from "@/components/ui/heading"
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
import { tokens } from "@/styles/tokens.stylex"

const transformOptions = [
  { value: "copy", label: "Copy value" },
  { value: "gutenberg_to_lexical", label: "Gutenberg → Rich text" },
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
                tables={inventory.customTables}
                onUpdate={updateTypeRule}
                postTypes={postTypes}
                rule={rule}
              />
            ))}
            <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
              <Button type="submit" variant="outline" disabled={processing}>
                Save mapping rules
              </Button>
            </Box>
          </Stack>
        )}
      </Form>
    </Box>
  )
}

export function TypeMappingCard({
  rule,
  inventoryType,
  tables,
  postTypes,
  onUpdate,
}: {
  rule: TypeMappingRule
  inventoryType?: InventoryPostType
  tables: InventoryTable[]
  postTypes: PostType[]
  onUpdate: (sourcePostType: string, nextRule: TypeMappingRule) => void
}) {
  const targetOptions = [
    { value: "", label: "Skip this WordPress post type" },
    ...postTypes.map((pt) => ({
      value: pt.id,
      label: `${pt.plural} (${pt.key})`,
    })),
  ]

  const targetType = postTypes.find((pt) => pt.id === rule.targetTypeId)

  const changeTargetType = useEventCallback((value: string | null) => {
    onUpdate(rule.sourcePostType, {
      ...rule,
      targetTypeId: value ?? "",
      fields: [],
    })
  })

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
        <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
          <Heading render={<h3>WordPress type: {rule.sourcePostType}</h3>} />
          {inventoryType && (
            <Text size="small" tone="muted">
              ({inventoryType.count} items)
            </Text>
          )}
        </Box>
        <Stack>
          <Label htmlFor={`target-type-${rule.sourcePostType}`}>
            Destination Halo CMS post type
          </Label>
          <Select value={rule.targetTypeId} onValueChange={changeTargetType}>
            <SelectTrigger id={`target-type-${rule.sourcePostType}`}>
              <SelectValue>
                {targetOptions.find((item) => item.value === rule.targetTypeId)
                  ?.label ?? rule.targetTypeId}
              </SelectValue>
            </SelectTrigger>
            <SelectPopup>
              <SelectItem value="">Skip this WordPress post type</SelectItem>
              {postTypes.map((pt) => (
                <SelectItem key={pt.id} value={pt.id}>
                  {pt.plural} ({pt.key})
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
        </Stack>
        {targetType && (
          <Stack>
            {rule.fields.map((fr, index) => (
              <FieldMappingRow
                key={`${fr.destinationFieldId}:${fr.sourcePath}:${fr.transform}`}
                index={index}
                inventoryType={inventoryType}
                tables={tables}
                onRemove={removeFieldRule}
                onUpdate={updateFieldRule}
                rule={fr}
                sourcePostType={rule.sourcePostType}
                targetType={targetType}
              />
            ))}
            <Box render={<div {...stylex.props(styles.wrappingRow)} />}>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={addFieldRule}
              >
                Add field rule
              </Button>
            </Box>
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
  tables,
  onUpdate,
  onRemove,
}: {
  sourcePostType: string
  index: number
  rule: FieldMappingRule
  targetType: PostType
  inventoryType?: InventoryPostType
  tables: InventoryTable[]
  onUpdate: (index: number, nextField: FieldMappingRule) => void
  onRemove: (index: number) => void
}) {
  const destinationOptions = [
    { value: "", label: "Choose destination field" },
    ...targetType.fields.map((field) => ({
      value: field.id,
      label: `${field.label} (${field.kind})`,
    })),
  ]

  const listId = `wp-src-${sourcePostType}-${index}`

  const sourceSuggestions = [
    "post.title",
    "post.slug",
    "post.content",
    "post.excerpt",
    "post.author",
    "post.published_at",
    ...(inventoryType?.metaKeys.map((key) => `meta.${key}`) ?? []),
  ]

  const changeSource = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      onUpdate(index, { ...rule, sourcePath: event.target.value })
    },
  )

  const changeTable = useEventCallback((name: string | null) => {
    onUpdate(index, {
      ...rule,
      tableName: name ?? "",
      sourcePath: `table.${name ?? ""}`,
      joinColumn: "",
    })
  })

  const changeColumn = useEventCallback((column: string | null) => {
    onUpdate(index, { ...rule, joinColumn: column ?? "" })
  })

  const changeTransform = useEventCallback((value: string | null) => {
    const firstTable = tables[0]

    if (value === "custom_table_join") {
      onUpdate(index, {
        ...rule,
        transform: value,
        sourcePath: firstTable ? `table.${firstTable.name}` : "",
        tableName: firstTable?.name,
        joinColumn:
          firstTable?.columns.find(
            (column) => column === `${sourcePostType}_id`,
          ) ?? "",
      })

      return
    }

    onUpdate(index, {
      destinationFieldId: rule.destinationFieldId,
      sourcePath:
        rule.transform === "custom_table_join" ? "post.title" : rule.sourcePath,
      transform: value ?? "",
    })
  })

  const changeDestination = useEventCallback((value: string | null) => {
    onUpdate(index, { ...rule, destinationFieldId: value ?? "" })
  })

  const handleRemove = useEventCallback(() => onRemove(index))

  return (
    <Box render={<div {...stylex.props(styles.ruleRow)} />}>
      {rule.transform === "custom_table_join" ? (
        <Stack>
          <Select value={rule.tableName ?? ""} onValueChange={changeTable}>
            <SelectTrigger aria-label={`Source table ${index + 1}`}>
              <SelectValue placeholder="Choose table" />
            </SelectTrigger>
            <SelectPopup>
              {tables.map((table) => (
                <SelectItem key={table.name} value={table.name}>
                  {table.name}
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
          <Select value={rule.joinColumn ?? ""} onValueChange={changeColumn}>
            <SelectTrigger aria-label={`Column matching post ID ${index + 1}`}>
              <SelectValue placeholder="Choose post ID column" />
            </SelectTrigger>
            <SelectPopup>
              {tables
                .find((table) => table.name === rule.tableName)
                ?.columns.map((column) => (
                  <SelectItem key={column} value={column}>
                    {column}
                  </SelectItem>
                ))}
            </SelectPopup>
          </Select>
        </Stack>
      ) : (
        <>
          {" "}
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
        </>
      )}
      <Select
        items={transformOptions}
        value={rule.transform}
        onValueChange={changeTransform}
      >
        <SelectTrigger aria-label={`Transform ${index + 1}`}>
          <SelectValue />
        </SelectTrigger>
        <SelectPopup>
          {transformOptions.map((opt) => (
            <SelectItem key={opt.value} value={opt.value}>
              {opt.label}
            </SelectItem>
          ))}
        </SelectPopup>
      </Select>
      <Select value={rule.destinationFieldId} onValueChange={changeDestination}>
        <SelectTrigger aria-label={`Destination field ${index + 1}`}>
          <SelectValue>
            {destinationOptions.find(
              (item) => item.value === rule.destinationFieldId,
            )?.label ?? rule.destinationFieldId}
          </SelectValue>
        </SelectTrigger>
        <SelectPopup>
          <SelectItem value="">Choose destination field</SelectItem>
          {targetType.fields.map((field) => (
            <SelectItem key={field.id} value={field.id}>
              {field.label} ({field.kind})
            </SelectItem>
          ))}
        </SelectPopup>
      </Select>
      <Button type="button" size="sm" variant="ghost" onClick={handleRemove}>
        Remove
      </Button>
    </Box>
  )
}

const styles = stylex.create({
  wrappingRow: {
    display: "flex",
    alignItems: "center",
    gap: "0.75rem",
    flexWrap: "wrap",
  },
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
    gridTemplateColumns: {
      default: "minmax(0, 1fr)",
      "@media (min-width: 1050px)":
        "minmax(0, 1fr) minmax(0, 11rem) minmax(0, 1fr) auto",
    },
    gap: `calc(${tokens["--spacing"]} * 2)`,
    alignItems: "center",
  },
})
