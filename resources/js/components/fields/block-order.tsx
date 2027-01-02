import type { DragEvent } from "react"

import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext"
import * as stylex from "@stylexjs/stylex"
import {
  $getNearestNodeFromDOMNode,
  $getNodeByKey,
  $getRoot,
  $getSelection,
  $isRangeSelection,
  HISTORY_PUSH_TAG,
  mergeRegister,
  COMMAND_PRIORITY_HIGH,
  DROP_COMMAND,
  DRAGOVER_COMMAND,
} from "lexical"
import { useState, useRef } from "react"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { useEventCallback } from "@/hooks/use-event-callback"
import { tokens } from "@/styles/tokens.stylex"

function $selectedBlock() {
  const selection = $getSelection()

  if (!$isRangeSelection(selection)) return null
  const block = selection.anchor.getNode().getTopLevelElement()

  if (!block || !block.is(selection.focus.getNode().getTopLevelElement()))
    return null

  return block
}

export function BlockOrder() {
  const [editor] = useLexicalComposerContext()
  const [index, setIndex] = useState(-1)
  const [count, setCount] = useState(0)
  const [message, setMessage] = useState("")
  const selected = useRef<string | null>(null)
  const dragged = useRef<string | null>(null)

  const move = useEventCallback((key: string | null, offset: number) => {
    if (!key || !editor.isEditable()) return
    editor.update(
      () => {
        const block = $getNodeByKey(key)

        if (!block?.getParent()?.is($getRoot())) return
        const destination = block.getIndexWithinParent() + offset
        const target = $getRoot().getChildAtIndex(destination)

        if (!target || target.is(block) || destination < 0) return

        if (offset < 0) target.insertBefore(block)
        else target.insertAfter(block)
        block.selectStart()
        setMessage(
          `Moved block to position ${destination + 1} of ${$getRoot().getChildrenSize()}.`,
        )
      },
      { tag: HISTORY_PUSH_TAG },
    )
  })

  const up = useEventCallback(() => move(selected.current, -1))
  const down = useEventCallback(() => move(selected.current, 1))

  const start = useEventCallback((event: DragEvent<HTMLButtonElement>) => {
    dragged.current = selected.current
    event.dataTransfer.effectAllowed = "move"
    event.dataTransfer.setData("application/x-halo-block", "move")
  })

  const end = useEventCallback(() => {
    dragged.current = null
  })

  const attach = useEventCallback((node: HTMLOutputElement | null) => {
    if (!node) return

    return mergeRegister(
      editor.registerUpdateListener(({ editorState }) =>
        editorState.read(() => {
          if (!$getSelection()) return
          const block = $selectedBlock()
          selected.current = block?.getKey() ?? null
          setIndex(block?.getIndexWithinParent() ?? -1)
          setCount($getRoot().getChildrenSize())
        }),
      ),
      editor.registerCommand(
        DRAGOVER_COMMAND,
        (event) => {
          if (!dragged.current) return false
          event.preventDefault()

          return true
        },
        COMMAND_PRIORITY_HIGH,
      ),
      editor.registerCommand(
        DROP_COMMAND,
        (event) => {
          const key = dragged.current

          if (!key) return false
          event.preventDefault()

          const target =
            event.target instanceof Node
              ? $getNearestNodeFromDOMNode(event.target)?.getTopLevelElement()
              : null

          const block = $getNodeByKey(key)

          if (block && target)
            move(
              key,
              target.getIndexWithinParent() - block.getIndexWithinParent(),
            )
          end()

          return true
        },
        COMMAND_PRIORITY_HIGH,
      ),
    )
  })

  return (
    <Box render={<div {...stylex.props(styles.actions)} />}>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        disabled={index <= 0}
        onClick={up}
      >
        Move block up
      </Button>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        disabled={index < 0 || index >= count - 1}
        onClick={down}
      >
        Move block down
      </Button>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        disabled={index < 0 || count < 2}
        draggable
        onDragStart={start}
        onDragEnd={end}
      >
        Drag selected block
      </Button>
      <output ref={attach}>{message}</output>
    </Box>
  )
}

const styles = stylex.create({
  actions: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: `calc(${tokens["--spacing"]} * 4)`,
  },
})
