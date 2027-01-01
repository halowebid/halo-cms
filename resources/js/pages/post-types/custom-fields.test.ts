import assert from "node:assert/strict"
import { test } from "node:test"

import { customFieldsForKind } from "./custom-fields.ts"

const registrations = [
  { pluginId: "one", key: "title", label: "Title", valueType: "string" },
  { pluginId: "one", key: "count", label: "Count", valueType: "integer" },
  { pluginId: "two", key: "enabled", label: "Enabled", valueType: "boolean" },
  { pluginId: "two", key: "price", label: "Price", valueType: "number" },
  { pluginId: "two", key: "other", label: "Other", valueType: "unknown" },
]

await test("offers only registrations matching the native field kind", () => {
  for (const [kind, key] of [
    ["text", "title"],
    ["integer", "count"],
    ["boolean", "enabled"],
    ["float", "price"],
  ] as const) {
    assert.deepEqual(
      customFieldsForKind(registrations, kind).map((item) => item.key),
      [key],
    )
  }

  assert.deepEqual(customFieldsForKind(registrations, "textarea"), [])
  assert.deepEqual(customFieldsForKind([], "text"), [])
})
