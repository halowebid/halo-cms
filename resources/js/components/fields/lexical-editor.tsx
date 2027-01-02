import type { ComponentProps, KeyboardEvent } from "react"

import { $createCodeNode, $isCodeNode } from "@lexical/code"
import {
  INSERT_ORDERED_LIST_COMMAND,
  INSERT_UNORDERED_LIST_COMMAND,
} from "@lexical/list"
import { LexicalComposer } from "@lexical/react/LexicalComposer"
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext"
import { ContentEditable } from "@lexical/react/LexicalContentEditable"
import { LexicalErrorBoundary } from "@lexical/react/LexicalErrorBoundary"
import { HistoryPlugin } from "@lexical/react/LexicalHistoryPlugin"
import { INSERT_HORIZONTAL_RULE_COMMAND } from "@lexical/react/LexicalHorizontalRuleNode"
import { HorizontalRulePlugin } from "@lexical/react/LexicalHorizontalRulePlugin"
import { LinkPlugin } from "@lexical/react/LexicalLinkPlugin"
import { ListPlugin } from "@lexical/react/LexicalListPlugin"
import { OnChangePlugin } from "@lexical/react/LexicalOnChangePlugin"
import { RichTextPlugin } from "@lexical/react/LexicalRichTextPlugin"
import { TablePlugin } from "@lexical/react/LexicalTablePlugin"
import {
  $createHeadingNode,
  $createQuoteNode,
  $isQuoteNode,
} from "@lexical/rich-text"
import { $setBlocksType } from "@lexical/selection"
import { INSERT_TABLE_COMMAND } from "@lexical/table"
import * as stylex from "@stylexjs/stylex"
import {
  $createParagraphNode,
  $getNearestNodeFromDOMNode,
  $getNodeByKey,
  DROP_COMMAND,
  SKIP_DOM_SELECTION_TAG,
  $isLineBreakNode,
  COMMAND_PRIORITY_HIGH,
  KEY_ENTER_COMMAND,
  PASTE_COMMAND,
  mergeRegister,
  $getSelection,
  $insertNodes,
  $isParagraphNode,
  $isRangeSelection,
  type EditorState,
  type SerializedEditorState,
} from "lexical"
import { useRef, useState, useSyncExternalStore } from "react"

import type { Field, FieldValue, JsonValue, MediaAsset } from "@/types/content"

import { Badge } from "@/components/ui/badge"
import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Text } from "@/components/ui/text"
import { useEventCallback } from "@/hooks/use-event-callback"
import { xsrfToken } from "@/lib/autosave"
import { isNumber, isString } from "@/lib/stylex"
import { tokens } from "@/styles/tokens.stylex"

import { BlockOrder } from "./block-order"
import {
  type ActiveFormatState,
  closedSlashState,
  createCalloutNode,
  createTOCNode,
  defaultFormatState,
  extractPlainWords,
  lexicalTheme,
  nodesForPreset,
  readActiveSelectionState,
  readSlashTrigger,
  createImageNode,
  serializeInitialEditorState,
  validBlockLink,
  type SlashTriggerState,
} from "./lexical-nodes"
import { LexicalToolbar } from "./lexical-toolbar"

const emptyAssets: MediaAsset[] = []

interface SlashCommandOption {
  id: string
  label: string
  group: string
  aliases: string[]
  minPreset: "article" | "page"
}

const slashOptions: SlashCommandOption[] = [
  {
    id: "h2",
    label: "Heading 2",
    group: "Text",
    aliases: ["h2", "heading", "section"],
    minPreset: "article",
  },
  {
    id: "h3",
    label: "Heading 3",
    group: "Text",
    aliases: ["h3", "subheading"],
    minPreset: "article",
  },
  {
    id: "quote",
    label: "Quote",
    group: "Text",
    aliases: ["quote", "blockquote"],
    minPreset: "article",
  },
  {
    id: "ul",
    label: "Bulleted list",
    group: "Text",
    aliases: ["list", "bullet", "ul"],
    minPreset: "article",
  },
  {
    id: "ol",
    label: "Numbered list",
    group: "Text",
    aliases: ["number", "ordered", "ol"],
    minPreset: "article",
  },
  {
    id: "code",
    label: "Code block",
    group: "Structure",
    aliases: ["code", "pre", "snippet"],
    minPreset: "article",
  },
  {
    id: "table",
    label: "Table (3x3)",
    group: "Structure",
    aliases: ["table", "grid"],
    minPreset: "article",
  },
  {
    id: "callout",
    label: "Callout note",
    group: "Structure",
    aliases: ["callout", "note", "alert", "tip"],
    minPreset: "article",
  },
  {
    id: "toc",
    label: "Table of contents",
    group: "Structure",
    aliases: ["toc", "contents", "outline"],
    minPreset: "article",
  },
  {
    id: "hr",
    label: "Divider",
    group: "Layout",
    aliases: ["hr", "divider", "separator"],
    minPreset: "page",
  },
]

function filterSlashOptions(
  preset: "compact" | "article" | "page",
  query: string,
): SlashCommandOption[] {
  if (preset === "compact") return []

  return slashOptions.filter((option) => {
    if (option.minPreset === "page" && preset !== "page") return false

    if (query.length === 0) return true

    return (
      option.label.toLowerCase().includes(query) ||
      option.aliases.some((alias) => alias.includes(query))
    )
  })
}

function subscribeClient() {
  return () => undefined
}

function isBrowser() {
  return true
}

function isServer() {
  return false
}

type JsonContainer =
  | {
      kind: "object"
      target: Record<string, JsonValue>
      key: string
      value: unknown
    }
  | { kind: "array"; target: JsonValue[]; index: number; value: unknown }

function normalizeJsonTree(raw: SerializedEditorState): JsonValue {
  const root: Record<string, JsonValue> = {}

  const stack: JsonContainer[] = Object.entries(raw).map(
    ([key, rawVal]: [string, unknown]) => ({
      kind: "object",
      target: root,
      key,
      value: rawVal,
    }),
  )

  while (stack.length > 0) {
    const task = stack.pop()

    if (!task) continue

    const val = task.value
    let resolved: JsonValue = null

    if (val === null || val === undefined) {
      resolved = null
    } else if (
      isString(val) ||
      isNumber(val) ||
      val === true ||
      val === false
    ) {
      resolved = val
    } else if (Array.isArray(val)) {
      const arr: JsonValue[] = []

      resolved = arr

      for (let i = 0; i < val.length; i++) {
        arr.push(null)
        stack.push({ kind: "array", target: arr, index: i, value: val[i] })
      }
    } else if (val instanceof Object) {
      const obj: Record<string, JsonValue> = {}

      resolved = obj

      for (const [k, v] of Object.entries(val)) {
        stack.push({ kind: "object", target: obj, key: k, value: v })
      }
    }

    if (task.kind === "object") {
      task.target[task.key] = resolved
    } else {
      task.target[task.index] = resolved
    }
  }

  return root
}

function onLexicalError(error: Error) {
  throw error
}

function formatPresetLabel(preset: "compact" | "article" | "page"): string {
  if (preset === "compact") return "Compact"

  if (preset === "page") return "Page"

  return "Article"
}

export function SlashCommandOptionButton({
  option,
  active,
  onSelect,
}: {
  option: SlashCommandOption
  active: boolean
  onSelect: (id: string) => void
}) {
  const handleClick = useEventCallback(() => onSelect(option.id))

  return (
    <Button
      type="button"
      size="sm"
      variant={active ? "secondary" : "ghost"}
      data-slash-active={active || undefined}
      onClick={handleClick}
      render={<button {...stylex.props(styles.slashItem)} />}
    >
      <Box render={<span />}>{option.label}</Box>
      <Badge variant="outline">{option.group}</Badge>
    </Button>
  )
}

export function SlashCommandMenu({
  preset,
  slash,
  activeIndex,
  onClose,
}: {
  preset: "compact" | "article" | "page"
  slash: SlashTriggerState
  activeIndex: number
  onClose: () => void
}) {
  const [editor] = useLexicalComposerContext()
  const matches = filterSlashOptions(preset, slash.query)

  const runCommand = useEventCallback((commandId: string) => {
    editor.update(() => {
      const selection = $getSelection()

      if ($isRangeSelection(selection)) {
        const top = selection.anchor.getNode().getTopLevelElementOrThrow()

        if ($isParagraphNode(top)) {
          top.clear()
        }
      }

      if (commandId === "h2") {
        const sel = $getSelection()

        if ($isRangeSelection(sel)) {
          $setBlocksType(sel, () => $createHeadingNode("h2"))
        }
      } else if (commandId === "h3") {
        const sel = $getSelection()

        if ($isRangeSelection(sel)) {
          $setBlocksType(sel, () => $createHeadingNode("h3"))
        }
      } else if (commandId === "quote") {
        const sel = $getSelection()

        if ($isRangeSelection(sel)) {
          $setBlocksType(sel, () => $createQuoteNode())
        }
      } else if (commandId === "code") {
        const sel = $getSelection()

        if ($isRangeSelection(sel)) {
          $setBlocksType(sel, () => $createCodeNode())
        }
      } else if (commandId === "callout") {
        $insertNodes([createCalloutNode("note", "Note", "Callout text")])
      } else if (commandId === "toc") {
        $insertNodes([createTOCNode("page", 4)])
      }
    })

    if (commandId === "ul") {
      editor.dispatchCommand(INSERT_UNORDERED_LIST_COMMAND, undefined)
    } else if (commandId === "ol") {
      editor.dispatchCommand(INSERT_ORDERED_LIST_COMMAND, undefined)
    } else if (commandId === "table") {
      editor.dispatchCommand(INSERT_TABLE_COMMAND, {
        columns: "3",
        rows: "3",
        includeHeaders: true,
      })
    } else if (commandId === "hr") {
      editor.dispatchCommand(INSERT_HORIZONTAL_RULE_COMMAND, undefined)
    }

    onClose()
    editor.focus()
  })

  if (!slash.open || preset === "compact") return null

  return (
    <Box
      render={
        <menu
          aria-label="Slash insert commands"
          {...stylex.props(styles.slashMenu)}
        />
      }
    >
      {matches.length > 0 ? (
        matches.map((option, idx) => (
          <SlashCommandOptionButton
            key={option.id}
            option={option}
            active={idx === activeIndex}
            onSelect={runCommand}
          />
        ))
      ) : (
        <Box render={<div {...stylex.props(styles.slashEmpty)} />}>
          <Text size="small" tone="muted">
            No commands match “/{slash.query}”. Press Escape to continue typing.
          </Text>
        </Box>
      )}
    </Box>
  )
}

function $multilineSelection() {
  const selection = $getSelection()

  if (!$isRangeSelection(selection)) return null
  const block = selection.anchor.getNode().getTopLevelElement()

  if (!$isQuoteNode(block) && !$isCodeNode(block)) return null

  if (!selection.focus.getNode().getTopLevelElement()?.is(block)) return null

  return { selection, block }
}

async function uploadDroppedImage(file: File) {
  const body = new FormData()
  body.set("file", file)
  body.set("name", file.name)

  const response = await fetch("/dashboard/media/assets", {
    method: "POST",
    body,
    headers: { Accept: "application/json", "X-XSRF-TOKEN": xsrfToken() },
    redirect: "error",
  })

  if (!response.ok) throw new Error("Upload failed")
  const asset: unknown = await response.json()

  if (
    !asset ||
    !(asset instanceof Object) ||
    !("isImage" in asset) ||
    asset.isImage !== true ||
    !("id" in asset) ||
    !isString(asset.id) ||
    !asset.id
  )
    throw new Error("Invalid image")

  return { id: asset.id, alt: file.name }
}

export function BlocksEditable({
  allowImages,
  ...props
}: ComponentProps<typeof ContentEditable> & { allowImages: boolean }) {
  const [editor] = useLexicalComposerContext()
  const [status, setStatus] = useState<"idle" | "pending" | "failed">("idle")

  const upload = useEventCallback(async (key: string, files: File[]) => {
    setStatus("pending")

    try {
      const results = await Promise.allSettled(files.map(uploadDroppedImage))

      const images = results.map((result) => {
        if (result.status === "rejected") throw new Error("Upload failed")

        return result.value
      })

      if (!editor.getRootElement() || !editor.isEditable()) return
      editor.update(
        () => {
          const block = $getNodeByKey(key)

          if (!block?.isAttached()) {
            setStatus("failed")

            return
          }

          const nodes = images.map((image) =>
            createImageNode(image.id, image.alt, ""),
          )

          for (const node of nodes.reverse()) block.insertAfter(node)

          if ($isParagraphNode(block) && block.isEmpty()) block.remove()
          setStatus("idle")
        },
        { tag: SKIP_DOM_SELECTION_TAG },
      )
    } catch {
      setStatus("failed")
    }
  })

  const drop = useEventCallback((event: DragEvent) => {
    const files = Array.from(event.dataTransfer?.files ?? [])

    if (!files.length) return false
    event.preventDefault()

    if (!allowImages || !editor.isEditable() || status === "pending")
      return true

    const target =
      event.target instanceof Node
        ? $getNearestNodeFromDOMNode(event.target)?.getTopLevelElement()
        : null

    if (
      !target ||
      files.length > 10 ||
      files.some(
        (file) =>
          !/^image\/(png|jpeg|webp|gif)$/.test(file.type) ||
          file.size > 16 * 1024 * 1024,
      )
    ) {
      setStatus("failed")

      return true
    }

    void upload(target.getKey(), files)

    return true
  })

  const attach = useEventCallback((node: HTMLDivElement | null) => {
    if (!node) return

    return mergeRegister(
      editor.registerCommand(DROP_COMMAND, drop, COMMAND_PRIORITY_HIGH),
      editor.registerCommand(
        PASTE_COMMAND,
        (event) => {
          if (!editor.isEditable() || !(event instanceof ClipboardEvent))
            return false
          const text = event.clipboardData?.getData("text/plain")
          const current = $multilineSelection()

          if (!text || !current) return false
          event.preventDefault()
          current.selection.insertRawText(text)

          return true
        },
        COMMAND_PRIORITY_HIGH,
      ),
      editor.registerCommand(
        KEY_ENTER_COMMAND,
        (event) => {
          if (
            !editor.isEditable() ||
            !event ||
            event.isComposing ||
            event.shiftKey
          )
            return false
          const current = $multilineSelection()

          if (!current || !current.selection.isCollapsed()) return false
          const { block, selection } = current
          const last = block.getLastChild()

          const atEnd =
            selection.anchor.getNode().is(block) &&
            selection.anchor.offset === block.getChildrenSize()

          event.preventDefault()

          if (atEnd && $isLineBreakNode(last)) {
            last.remove()
            const paragraph = $createParagraphNode()
            block.insertAfter(paragraph)
            paragraph.select()
          } else {
            selection.insertLineBreak(false)
          }

          return true
        },
        COMMAND_PRIORITY_HIGH,
      ),
    )
  })

  return (
    <>
      <ContentEditable {...props} ref={attach} />
      {status === "pending" && <output>Uploading images…</output>}
      {status === "failed" && (
        <Text role="alert">
          Could not insert images. Check the media library before retrying. Drop
          up to 10 PNG, JPEG, GIF or WebP files, each at most 16 MiB.
        </Text>
      )}
    </>
  )
}

export function RichTextFieldInput({
  field,
  value,
  onChange,
  preview,
  controlId,
  describedBy,
  mediaAssets = emptyAssets,
}: {
  field: Field
  value: FieldValue | undefined
  onChange?: (value: FieldValue) => void
  preview?: boolean
  controlId?: string
  describedBy?: string
  mediaAssets?: MediaAsset[]
}) {
  const hydrated = useSyncExternalStore(subscribeClient, isBrowser, isServer)
  const preset = field.constraints?.editorPreset ?? "article"
  const [wordCount, setWordCount] = useState(() => extractPlainWords(value))

  const [activeFormat, setActiveFormat] =
    useState<ActiveFormatState>(defaultFormatState)

  const [slash, setSlash] = useState<SlashTriggerState>(closedSlashState)
  const [slashIndex, setSlashIndex] = useState(0)

  const initialSerialized = serializeInitialEditorState(value)
  const lastSerializedRef = useRef<string>(initialSerialized ?? "")

  const [initialConfig] = useState(() => ({
    namespace: `halo-rt-${field.id}`,
    editable: !preview,
    theme: lexicalTheme,
    nodes: nodesForPreset(preset),
    editorState: initialSerialized,
    onError: onLexicalError,
  }))

  const closeSlash = useEventCallback(() => {
    setSlash(closedSlashState)
    setSlashIndex(0)
  })

  const handleEditorChange = useEventCallback((editorState: EditorState) => {
    setActiveFormat(readActiveSelectionState(editorState))

    if (!preview && preset !== "compact") {
      const nextSlash = readSlashTrigger(editorState)

      setSlash(nextSlash)

      if (nextSlash.query !== slash.query || !nextSlash.open) setSlashIndex(0)
    }

    if (preview || !onChange) return

    const serialized = editorState.toJSON()
    const encoded = JSON.stringify(serialized)

    if (encoded === lastSerializedRef.current) return

    lastSerializedRef.current = encoded
    const nextValue = normalizeJsonTree(serialized)

    setWordCount(extractPlainWords(nextValue))
    onChange(nextValue)
  })

  const handleKeyDown = useEventCallback(
    (event: KeyboardEvent<HTMLDivElement>) => {
      if (!slash.open || event.nativeEvent.isComposing) return

      const matches = filterSlashOptions(preset, slash.query)

      if (event.key === "Enter" && matches.length > 0) {
        const command = event.currentTarget
          .closest("[data-halo-rt-shell]")
          ?.querySelector<HTMLButtonElement>("button[data-slash-active]")

        if (!command) return
        event.preventDefault()
        event.stopPropagation()
        command.click()
      } else if (event.key === "Escape") {
        event.preventDefault()
        event.stopPropagation()
        closeSlash()
      } else if (event.key === "ArrowDown" && matches.length > 0) {
        event.preventDefault()
        event.stopPropagation()
        setSlashIndex((prev) => (prev + 1) % matches.length)
      } else if (event.key === "ArrowUp" && matches.length > 0) {
        event.preventDefault()
        event.stopPropagation()
        setSlashIndex((prev) => (prev - 1 + matches.length) % matches.length)
      }
    },
  )

  if (!hydrated) {
    return (
      <Box render={<div id={controlId} {...stylex.props(styles.fallback)} />}>
        <Text size="small" tone="muted">
          Rich text editor ({formatPresetLabel(preset)}) — {wordCount}{" "}
          {wordCount === 1 ? "word" : "words"}.
        </Text>
      </Box>
    )
  }

  return (
    <Box
      render={
        <div
          data-halo-rt-shell=""
          {...stylex.props(styles.shell, preview && styles.readonlyShell)}
        />
      }
    >
      <LexicalComposer initialConfig={initialConfig}>
        {!preview && (
          <LexicalToolbar
            activeFormat={activeFormat}
            mediaAssets={mediaAssets}
            preset={preset}
          />
        )}
        <Box render={<div {...stylex.props(styles.canvas)} />}>
          <RichTextPlugin
            contentEditable={
              <BlocksEditable
                allowImages={preset !== "compact"}
                id={controlId}
                aria-label={field.label || "Rich text editor"}
                aria-describedby={describedBy}
                aria-placeholder="Start writing or type / for commands..."
                onKeyDownCapture={handleKeyDown}
                placeholder={
                  <Box render={<div {...stylex.props(styles.placeholder)} />}>
                    {preset === "compact"
                      ? "Start writing..."
                      : "Start writing or type / for commands..."}
                  </Box>
                }
                {...stylex.props(styles.editable)}
              />
            }
            ErrorBoundary={LexicalErrorBoundary}
          />
          {!preview && (
            <SlashCommandMenu
              preset={preset}
              slash={slash}
              activeIndex={slashIndex}
              onClose={closeSlash}
            />
          )}
        </Box>
        {!preview && <BlockOrder />}
        <HistoryPlugin />
        <LinkPlugin validateUrl={validBlockLink} />
        {preset !== "compact" && <ListPlugin />}
        {preset !== "compact" && <TablePlugin />}
        {preset === "page" && <HorizontalRulePlugin />}
        <OnChangePlugin onChange={handleEditorChange} />
      </LexicalComposer>
      <Box render={<div {...stylex.props(styles.footer)} />}>
        <Badge variant="secondary">{formatPresetLabel(preset)}</Badge>
        <Box render={<span {...stylex.props(styles.count)} />}>
          {wordCount} {wordCount === 1 ? "word" : "words"}
        </Box>
      </Box>
    </Box>
  )
}

const styles = stylex.create({
  shell: {
    backgroundColor: tokens["--control-background"],
    borderColor: tokens["--card-border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    boxShadow: tokens["--shadow-sm"],
    overflow: "hidden",
  },
  readonlyShell: {
    backgroundColor: tokens["--muted"],
  },
  fallback: {
    backgroundColor: tokens["--control-background"],
    borderColor: tokens["--card-border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    padding: "1rem",
    minBlockSize: "10rem",
  },
  canvas: {
    position: "relative",
    paddingBlock: `calc(${tokens["--spacing"]} * 4)`,
    paddingInline: "clamp(1rem, 2.5vw, 1.5rem)",
  },
  editable: {
    minBlockSize: "13rem",
    maxInlineSize: "68ch",
    outline: "none",
    color: tokens["--foreground"],
    fontFamily: tokens["--font-sans"],
    fontSize: "0.9375rem",
    lineHeight: 1.7,
    overflowWrap: "anywhere",
  },
  placeholder: {
    position: "absolute",
    insetBlockStart: `calc(${tokens["--spacing"]} * 4)`,
    insetInlineStart: "clamp(1rem, 2.5vw, 1.5rem)",
    color: tokens["--muted-foreground"],
    fontSize: "0.9375rem",
    lineHeight: 1.7,
    pointerEvents: "none",
    userSelect: "none",
  },
  slashMenu: {
    marginBlockStart: `calc(${tokens["--spacing"]} * 2)`,
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 0.5)`,
    maxInlineSize: "20rem",
    backgroundColor: tokens["--popover"],
    borderColor: tokens["--border"],
    borderRadius: tokens["--radius"],
    borderStyle: "solid",
    borderWidth: 1,
    boxShadow: tokens["--shadow-md"],
    padding: `calc(${tokens["--spacing"]} * 1.5)`,
  },
  slashItem: {
    inlineSize: "100%",
    justifyContent: "space-between",
  },
  slashEmpty: {
    padding: `calc(${tokens["--spacing"]} * 1.5)`,
  },
  footer: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: `calc(${tokens["--spacing"]} * 3)`,
    backgroundColor: tokens["--muted"],
    borderBlockStartColor: tokens["--border"],
    borderBlockStartStyle: "solid",
    borderBlockStartWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 1.5)`,
    paddingInline: `calc(${tokens["--spacing"]} * 3)`,
  },
  count: {
    color: tokens["--muted-foreground"],
    fontSize: "0.75rem",
    fontVariantNumeric: "tabular-nums",
  },
})
