import * as stylex from "@stylexjs/stylex"
import { useState } from "react"

import { Box } from "@/components/ui/box"
import { Checkbox } from "@/components/ui/checkbox"
import { Label } from "@/components/ui/label"
import { useEventCallback } from "@/hooks/use-event-callback"

const actions = ["create", "read", "update", "delete", "publish"] as const

type Action = (typeof actions)[number]

interface ContentType {
  key: string
  label: string
  singleton: boolean
}

interface Cell {
  type: ContentType
  action: Action
}

export function MatrixCheckbox({
  label,
  cells,
  targetType,
  targetAction,
  grants,
  update,
}: {
  label: string
  cells: Cell[]
  targetType?: ContentType
  targetAction?: Action
  grants: Record<string, string[]>
  update: (targets: Cell[], checked: boolean) => void
}) {
  const targets = cells.filter(
    (cell) =>
      (targetType === undefined || cell.type === targetType) &&
      (targetAction === undefined || cell.action === targetAction),
  )

  const count = targets.filter(({ type, action }) =>
    grants[type.key]?.includes(action),
  ).length

  const handleChange = useEventCallback((checked: boolean) => {
    update(targets, checked)
  })

  return (
    <Checkbox
      aria-label={label}
      checked={targets.length > 0 && count === targets.length}
      disabled={targets.length === 0}
      indeterminate={count > 0 && count < targets.length}
      onCheckedChange={handleChange}
    />
  )
}

function availableActions(type: ContentType) {
  return actions.filter(
    (action) => !type.singleton || (action !== "create" && action !== "delete"),
  )
}

export function RoleActionMatrix({
  types,
  initial,
}: {
  types: ContentType[]
  initial?: Record<string, string[]>
}) {
  const [explicit, setExplicit] = useState(initial !== undefined)
  const [grants, setGrants] = useState<Record<string, string[]>>(initial ?? {})

  const cells = types.flatMap((type) =>
    availableActions(type).map((action) => ({ type, action })),
  )

  function selected(type: ContentType, action: Action) {
    return (
      Object.hasOwn(grants, type.key) &&
      grants[type.key]?.includes(action) === true
    )
  }

  const update = useEventCallback((targets: Cell[], checked: boolean) => {
    setGrants((current) => {
      const next = { ...current }

      for (const { type, action } of targets) {
        const currentActions = Object.hasOwn(next, type.key)
          ? (next[type.key] ?? [])
          : []

        next[type.key] = checked
          ? [...new Set([...currentActions, action])]
          : currentActions.filter((item) => item !== action)
      }

      return next
    })
  })

  const value = Object.fromEntries(
    types.map((type) => [
      type.key,
      availableActions(type).filter((action) => selected(type, action)),
    ]),
  )

  return (
    <Box>
      <Label>
        <Checkbox checked={explicit} onCheckedChange={setExplicit} />
        Use explicit content action grants
      </Label>
      <input
        name="contentActionsJson"
        type="hidden"
        value={explicit ? JSON.stringify(value) : ""}
      />
      {explicit && (
        <Box render={<div {...stylex.props(styles.tableContainer)} />}>
          <table>
            <caption>Content action grants</caption>
            <thead>
              <tr>
                <th scope="col">Content type</th>
                <th scope="col">
                  All actions
                  <MatrixCheckbox
                    label="Select all content actions"
                    cells={cells}
                    grants={grants}
                    update={update}
                  />
                </th>
                {actions.map((action) => (
                  <th key={action} scope="col">
                    {action}
                    <MatrixCheckbox
                      label={`Select ${action} for all content types`}
                      cells={cells}
                      targetAction={action}
                      grants={grants}
                      update={update}
                    />
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {types.map((type) => (
                <tr key={type.key}>
                  <th scope="row">{type.label}</th>
                  <td>
                    <MatrixCheckbox
                      label={`Select all actions for ${type.label}`}
                      cells={cells}
                      targetType={type}
                      grants={grants}
                      update={update}
                    />
                  </td>
                  {actions.map((action) => (
                    <td key={action}>
                      {type.singleton &&
                      (action === "create" || action === "delete") ? (
                        <Box render={<span aria-label="Not available" />}>
                          —
                        </Box>
                      ) : (
                        <MatrixCheckbox
                          label={`${action} ${type.label}`}
                          cells={cells}
                          targetType={type}
                          targetAction={action}
                          grants={grants}
                          update={update}
                        />
                      )}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </Box>
      )}
    </Box>
  )
}

const styles = stylex.create({
  tableContainer: {
    maxWidth: "100%",
    overflowX: "auto",
  },
})
