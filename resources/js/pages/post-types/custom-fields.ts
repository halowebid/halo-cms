import type { CustomFieldRegistration, FieldKind } from "@/types/content"

export function customFieldsForKind(
  registrations: CustomFieldRegistration[],
  kind: FieldKind,
) {
  return registrations.filter((item) => {
    switch (item.valueType) {
      case "string":
        return kind === "text"
      case "integer":
        return kind === "integer"
      case "boolean":
        return kind === "boolean"
      case "number":
        return kind === "float"
      default:
        return false
    }
  })
}
