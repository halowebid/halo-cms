import type { ChangeEvent, MouseEvent } from "react"

import { Link } from "@inertiajs/react"
import { $createCodeNode, $isCodeNode } from "@lexical/code"
import { $isLinkNode, TOGGLE_LINK_COMMAND } from "@lexical/link"
import {
  INSERT_ORDERED_LIST_COMMAND,
  INSERT_UNORDERED_LIST_COMMAND,
} from "@lexical/list"
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext"
import { INSERT_HORIZONTAL_RULE_COMMAND } from "@lexical/react/LexicalHorizontalRuleNode"
import { $createHeadingNode, $createQuoteNode } from "@lexical/rich-text"
import { $setBlocksType } from "@lexical/selection"
import { INSERT_TABLE_COMMAND } from "@lexical/table"
import * as stylex from "@stylexjs/stylex"
import {
  $createParagraphNode,
  $createNodeSelection,
  $getNearestNodeFromDOMNode,
  $setSelection,
  $getSelection,
  $getNodeByKey,
  $createTextNode,
  $insertNodes,
  $isRangeSelection,
  FORMAT_TEXT_COMMAND,
  CLICK_COMMAND,
  COMMAND_PRIORITY_HIGH,
  INDENT_CONTENT_COMMAND,
  OUTDENT_CONTENT_COMMAND,
  REDO_COMMAND,
  UNDO_COMMAND,
} from "lexical"
import {
  BoldIcon,
  BookmarkIcon,
  CodeIcon,
  ImageIcon,
  InfoIcon,
  ItalicIcon,
  Link2Icon,
  ListIcon,
  ListIndentIncreaseIcon,
  ListIndentDecreaseIcon,
  ListOrderedIcon,
  ListTreeIcon,
  MinusIcon,
  Redo2Icon,
  StrikethroughIcon,
  TableIcon,
  UnderlineIcon,
  Undo2Icon,
  UnlinkIcon,
  VideoIcon,
} from "lucide-react"
import { useId, useState } from "react"

import type { MediaAsset } from "@/types/content"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { HStack } from "@/components/ui/hstack"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Popover, PopoverPopup, PopoverTrigger } from "@/components/ui/popover"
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

import {
  $hasCompatibleSelection,
  type ActiveFormatState,
  type BlockType,
  type CalloutIntent,
  createCalloutNode,
  createEmbedNode,
  createFootnoteNode,
  createImageNode,
  ImageNode,
  createTOCNode,
  parseEmbedURL,
  validBlockLink,
} from "./lexical-nodes"

const blockLabels = new Map<BlockType, string>([
  ["paragraph", "Paragraph"],
  ["h2", "Heading 2"],
  ["h3", "Heading 3"],
  ["quote", "Quote"],
  ["code", "Code block"],
  ["ul", "Bulleted list"],
  ["ol", "Numbered list"],
])

const calloutLabels = new Map<CalloutIntent, string>([
  ["note", "Note"],
  ["tip", "Tip"],
  ["warning", "Warning"],
  ["important", "Important"],
])

function keepSelection(event: MouseEvent<HTMLButtonElement>) {
  event.preventDefault()
}

export function LexicalToolbar({
  preset,
  mediaAssets,
  activeFormat,
}: {
  preset: "compact" | "article" | "page"
  mediaAssets: MediaAsset[]
  activeFormat: ActiveFormatState
}) {
  const [editor] = useLexicalComposerContext()

  const attachToolbar = useEventCallback((element: HTMLDivElement | null) => {
    if (!element) return

    const unregisterFormat = editor.registerCommand(
      FORMAT_TEXT_COMMAND,
      () => !$hasCompatibleSelection(),
      COMMAND_PRIORITY_HIGH,
    )

    const unregisterLink = editor.registerCommand(
      TOGGLE_LINK_COMMAND,
      () => !$hasCompatibleSelection(),
      COMMAND_PRIORITY_HIGH,
    )

    const unregisterClick = editor.registerCommand(
      CLICK_COMMAND,
      (event) => {
        if (!(event.target instanceof HTMLElement)) return false
        const node = $getNearestNodeFromDOMNode(event.target)

        if (!(node instanceof ImageNode)) return false
        const selection = $createNodeSelection()

        selection.add(node.getKey())
        $setSelection(selection)

        return true
      },
      COMMAND_PRIORITY_HIGH,
    )

    return () => {
      unregisterFormat()
      unregisterLink()
      unregisterClick()
    }
  })

  return (
    <Box
      render={
        <div
          ref={attachToolbar}
          role="toolbar"
          aria-label="Rich text formatting"
          {...stylex.props(styles.toolbar)}
        />
      }
    >
      <HistoryControls />
      <ToolbarDivider />
      {preset !== "compact" && (
        <>
          <BlockTypeSelect
            blockType={activeFormat.blockType}
            disabled={!activeFormat.singleBlock}
          />
          <ToolbarDivider />
        </>
      )}
      {activeFormat.blockType === "code" && activeFormat.singleBlock && (
        <CodeLanguageSelect language={activeFormat.language} />
      )}
      <fieldset
        disabled={!activeFormat.selectionCompatible}
        {...stylex.props(styles.controls)}
      >
        <InlineMarkControls activeFormat={activeFormat} />
        <ToolbarDivider />
        <LinkPopoverControl isLink={activeFormat.isLink} />
      </fieldset>
      {preset !== "compact" && (
        <>
          <ToolbarDivider />
          <fieldset
            disabled={!activeFormat.selectionCompatible}
            {...stylex.props(styles.controls)}
          >
            <BlockInsertControls
              blockType={activeFormat.blockType}
              mediaAssets={mediaAssets}
              preset={preset}
            />
          </fieldset>
        </>
      )}
    </Box>
  )
}

export function ToolbarDivider() {
  return <Box render={<span aria-hidden {...stylex.props(styles.divider)} />} />
}

export function HistoryControls() {
  const [editor] = useLexicalComposerContext()

  const undo = useEventCallback(() => {
    editor.dispatchCommand(UNDO_COMMAND, undefined)
  })

  const redo = useEventCallback(() => {
    editor.dispatchCommand(REDO_COMMAND, undefined)
  })

  return (
    <Box render={<div {...stylex.props(styles.group)} />}>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label="Undo"
        title="Undo (Ctrl+Z)"
        onMouseDown={keepSelection}
        onClick={undo}
      >
        <Undo2Icon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label="Redo"
        title="Redo (Ctrl+Shift+Z)"
        onMouseDown={keepSelection}
        onClick={redo}
      >
        <Redo2Icon size={15} aria-hidden />
      </Button>
    </Box>
  )
}

export function BlockTypeSelect({
  blockType,
  disabled,
}: {
  blockType: BlockType
  disabled: boolean
}) {
  const [editor] = useLexicalComposerContext()

  const changeBlock = useEventCallback((next: string | null) => {
    if (!next) return

    if (next === "ul") {
      editor.dispatchCommand(INSERT_UNORDERED_LIST_COMMAND, undefined)
      editor.focus()

      return
    }

    if (next === "ol") {
      editor.dispatchCommand(INSERT_ORDERED_LIST_COMMAND, undefined)
      editor.focus()

      return
    }

    editor.update(() => {
      const selection = $getSelection()

      if (!$isRangeSelection(selection)) return

      if (next === "h2") {
        $setBlocksType(selection, () => $createHeadingNode("h2"))
      } else if (next === "h3") {
        $setBlocksType(selection, () => $createHeadingNode("h3"))
      } else if (next === "quote") {
        $setBlocksType(selection, () => $createQuoteNode())
      } else if (next === "code") {
        $setBlocksType(selection, () => $createCodeNode())
      } else {
        $setBlocksType(selection, () => $createParagraphNode())
      }
    })
    editor.focus()
  })

  return (
    <Box render={<div {...stylex.props(styles.blockSelect)} />}>
      <Select value={blockType} onValueChange={changeBlock} disabled={disabled}>
        <SelectTrigger size="sm" aria-label="Text style">
          <SelectValue>{blockLabels.get(blockType) ?? "Paragraph"}</SelectValue>
        </SelectTrigger>
        <SelectPopup>
          <SelectItem value="paragraph">Paragraph</SelectItem>
          <SelectItem value="h2">Heading 2</SelectItem>
          <SelectItem value="h3">Heading 3</SelectItem>
          <SelectItem value="quote">Quote</SelectItem>
          <SelectItem value="code">Code block</SelectItem>
          <SelectItem value="ul">Bulleted list</SelectItem>
          <SelectItem value="ol">Numbered list</SelectItem>
        </SelectPopup>
      </Select>
    </Box>
  )
}

const codeLanguages = new Map([
  ["plain", "Plain text"],
  ["javascript", "JavaScript"],
  ["typescript", "TypeScript"],
  ["go", "Go"],
  ["python", "Python"],
  ["html", "HTML"],
  ["css", "CSS"],
  ["json", "JSON"],
  ["sql", "SQL"],
  ["bash", "Shell"],
])

export function CodeLanguageSelect({
  language = "plain",
}: {
  language?: string
}) {
  const [editor] = useLexicalComposerContext()

  const changeLanguage = useEventCallback((next: string | null) => {
    if (!next || !codeLanguages.has(next)) return
    editor.update(() => {
      const selection = $getSelection()

      if (!$isRangeSelection(selection)) return
      const node = selection.anchor.getNode().getTopLevelElement()

      if ($isCodeNode(node)) node.setLanguage(next)
    })
    editor.focus()
  })

  return (
    <Select value={language} onValueChange={changeLanguage}>
      <SelectTrigger aria-label="Code language" size="sm">
        <SelectValue>{codeLanguages.get(language) ?? language}</SelectValue>
      </SelectTrigger>
      <SelectPopup>
        {Array.from(codeLanguages, ([key, label]) => (
          <SelectItem key={key} value={key}>
            {label}
          </SelectItem>
        ))}
      </SelectPopup>
    </Select>
  )
}

export function InlineMarkControls({
  activeFormat,
}: {
  activeFormat: ActiveFormatState
}) {
  const [editor] = useLexicalComposerContext()

  const formatBold = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "bold")
  })

  const formatItalic = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "italic")
  })

  const formatUnderline = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "underline")
  })

  const formatStrike = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "strikethrough")
  })

  const formatCode = useEventCallback(() => {
    editor.dispatchCommand(FORMAT_TEXT_COMMAND, "code")
  })

  return (
    <Box render={<div {...stylex.props(styles.group)} />}>
      <Button
        type="button"
        size="icon-sm"
        variant={activeFormat.bold ? "secondary" : "ghost"}
        aria-label="Bold"
        aria-pressed={activeFormat.bold}
        title="Bold (Ctrl+B)"
        onMouseDown={keepSelection}
        onClick={formatBold}
      >
        <BoldIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant={activeFormat.italic ? "secondary" : "ghost"}
        aria-label="Italic"
        aria-pressed={activeFormat.italic}
        title="Italic (Ctrl+I)"
        onMouseDown={keepSelection}
        onClick={formatItalic}
      >
        <ItalicIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant={activeFormat.underline ? "secondary" : "ghost"}
        aria-label="Underline"
        aria-pressed={activeFormat.underline}
        title="Underline (Ctrl+U)"
        onMouseDown={keepSelection}
        onClick={formatUnderline}
      >
        <UnderlineIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant={activeFormat.strikethrough ? "secondary" : "ghost"}
        aria-label="Strikethrough"
        aria-pressed={activeFormat.strikethrough}
        title="Strikethrough"
        onMouseDown={keepSelection}
        onClick={formatStrike}
      >
        <StrikethroughIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant={activeFormat.code ? "secondary" : "ghost"}
        aria-label="Inline code"
        aria-pressed={activeFormat.code}
        title="Inline code"
        onMouseDown={keepSelection}
        onClick={formatCode}
      >
        <CodeIcon size={15} aria-hidden />
      </Button>
    </Box>
  )
}

export function LinkPopoverControl({ isLink }: { isLink: boolean }) {
  const [editor] = useLexicalComposerContext()
  const id = useId()
  const [open, setOpen] = useState(false)
  const [url, setUrl] = useState("")
  const [label, setLabel] = useState("")
  const [newTab, setNewTab] = useState(false)
  const [invalid, setInvalid] = useState(false)
  const [linkKey, setLinkKey] = useState<string | null>(null)

  const changeOpen = useEventCallback((next: boolean) => {
    if (next) {
      const current = editor.getEditorState().read(() => {
        const selection = $getSelection()

        if (!$isRangeSelection(selection)) return null
        const node = selection.anchor.getNode()
        const link = $isLinkNode(node) ? node : node.getParent()

        if (!$isLinkNode(link)) return null

        return {
          key: link.getKey(),
          url: link.getURL(),
          label: link.getTextContent(),
          newTab: link.getTarget() === "_blank",
        }
      })

      setLinkKey(current?.key ?? null)
      setLabel(current?.label ?? "")
      setUrl(current?.url ?? "")
      setNewTab(current?.newTab ?? false)
      setInvalid(false)
    }

    setOpen(next)
  })

  const changeLabel = useEventCallback((event: ChangeEvent<HTMLInputElement>) =>
    setLabel(event.target.value),
  )

  const handleUrlChange = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setUrl(event.target.value)
      setInvalid(false)
    },
  )

  const close = useEventCallback(() => {
    setOpen(false)
    editor.focus()
  })

  const applyLink = useEventCallback(() => {
    const trimmed = url.trim()

    if (!validBlockLink(trimmed)) {
      setInvalid(true)

      return
    }

    const target = newTab ? "_blank" : null
    const rel = "noopener noreferrer"

    if (linkKey) {
      editor.update(() => {
        const link = $getNodeByKey(linkKey)

        if (!$isLinkNode(link)) return
        link.setURL(trimmed).setTarget(target).setRel(rel)

        if (label !== link.getTextContent())
          link.splice(0, link.getChildrenSize(), [
            $createTextNode(label || trimmed),
          ])
        link.selectEnd()
      })
    } else
      editor.dispatchCommand(TOGGLE_LINK_COMMAND, { url: trimmed, target, rel })
    close()
  })

  const removeLink = useEventCallback(() => {
    editor.dispatchCommand(TOGGLE_LINK_COMMAND, null)
    close()
  })

  return (
    <Popover open={open} onOpenChange={changeOpen}>
      <PopoverTrigger
        render={
          <Button
            type="button"
            size="icon-sm"
            variant={isLink ? "secondary" : "ghost"}
            aria-label="Insert or edit link"
            onMouseDown={keepSelection}
            aria-pressed={isLink}
            title="Link"
          />
        }
      >
        <Link2Icon size={15} aria-hidden />
      </PopoverTrigger>
      <PopoverPopup align="start">
        <Box render={<div {...stylex.props(styles.popoverBody)} />}>
          <Stack>
            {linkKey && (
              <>
                <Label htmlFor={`${id}-label`}>Link label</Label>
                <Input
                  id={`${id}-label`}
                  value={label}
                  onChange={changeLabel}
                />
              </>
            )}
            <Label htmlFor={id}>Link URL</Label>
            <Input
              id={id}
              aria-invalid={invalid}
              aria-describedby={invalid ? `${id}-error` : undefined}
              size="sm"
              value={url}
              placeholder="https://example.com or /about"
              onChange={handleUrlChange}
            />
            {invalid && (
              <Text role="alert" id={`${id}-error`} tone="destructive">
                Enter a valid link: HTTP, HTTPS, mailto, tel, /path or
                #fragment.
              </Text>
            )}
            <HStack>
              <Checkbox
                id={`${id}-new`}
                checked={newTab}
                onCheckedChange={setNewTab}
              />
              <Label htmlFor={`${id}-new`}>Open in new tab</Label>
            </HStack>
            <HStack>
              <Button type="button" size="sm" variant="ghost" onClick={close}>
                Cancel
              </Button>
              <Button type="button" size="sm" onClick={applyLink}>
                Apply link
              </Button>
              {linkKey && (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={removeLink}
                >
                  <UnlinkIcon size={14} aria-hidden />
                  Remove
                </Button>
              )}
            </HStack>
          </Stack>
        </Box>
      </PopoverPopup>
    </Popover>
  )
}

export function BlockInsertControls({
  blockType,
  mediaAssets,
  preset,
}: {
  blockType: BlockType
  mediaAssets: MediaAsset[]
  preset: "compact" | "article" | "page"
}) {
  const [editor] = useLexicalComposerContext()

  const insertBullets = useEventCallback(() => {
    editor.dispatchCommand(INSERT_UNORDERED_LIST_COMMAND, undefined)
  })

  const insertNumbers = useEventCallback(() => {
    editor.dispatchCommand(INSERT_ORDERED_LIST_COMMAND, undefined)
  })

  const inList = blockType === "ol" || blockType === "ul"

  const indent = useEventCallback(() => {
    editor.dispatchCommand(INDENT_CONTENT_COMMAND, undefined)
  })

  const outdent = useEventCallback(() => {
    editor.dispatchCommand(OUTDENT_CONTENT_COMMAND, undefined)
  })

  const insertTable = useEventCallback(() => {
    editor.dispatchCommand(INSERT_TABLE_COMMAND, {
      columns: "3",
      rows: "3",
      includeHeaders: true,
    })
  })

  const insertTOC = useEventCallback(() => {
    editor.update(() => {
      $insertNodes([createTOCNode("page", 4)])
    })
    editor.focus()
  })

  const insertDivider = useEventCallback(() => {
    editor.dispatchCommand(INSERT_HORIZONTAL_RULE_COMMAND, undefined)
  })

  return (
    <Box render={<div {...stylex.props(styles.group)} />}>
      <Button
        type="button"
        size="icon-sm"
        variant={blockType === "ul" ? "secondary" : "ghost"}
        aria-label="Bulleted list"
        aria-pressed={blockType === "ul"}
        title="Bulleted list"
        onMouseDown={keepSelection}
        onClick={insertBullets}
      >
        <ListIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant={blockType === "ol" ? "secondary" : "ghost"}
        aria-label="Numbered list"
        aria-pressed={blockType === "ol"}
        title="Numbered list"
        onMouseDown={keepSelection}
        onClick={insertNumbers}
      >
        <ListOrderedIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label="Indent list item"
        title="Indent list item"
        disabled={!inList}
        onMouseDown={keepSelection}
        onClick={indent}
      >
        <ListIndentIncreaseIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label="Outdent list item"
        title="Outdent list item"
        disabled={!inList}
        onMouseDown={keepSelection}
        onClick={outdent}
      >
        <ListIndentDecreaseIcon size={15} aria-hidden />
      </Button>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label="Insert table"
        title="Insert 3x3 table"
        onMouseDown={keepSelection}
        onClick={insertTable}
      >
        <TableIcon size={15} aria-hidden />
      </Button>
      <CalloutPopoverControl />
      <FootnotePopoverControl />
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label="Insert table of contents"
        title="Insert table of contents"
        onMouseDown={keepSelection}
        onClick={insertTOC}
      >
        <ListTreeIcon size={15} aria-hidden />
      </Button>
      {preset === "page" && (
        <>
          <EmbedPopoverControl />
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            aria-label="Insert divider"
            title="Insert divider"
            onMouseDown={keepSelection}
            onClick={insertDivider}
          >
            <MinusIcon size={15} aria-hidden />
          </Button>
        </>
      )}
      <ImagePopoverControl mediaAssets={mediaAssets} />
    </Box>
  )
}

export function CalloutPopoverControl() {
  const [editor] = useLexicalComposerContext()
  const [open, setOpen] = useState(false)
  const [intent, setIntent] = useState<CalloutIntent>("note")
  const [title, setTitle] = useState("")
  const [body, setBody] = useState("")

  const handleIntentChange = useEventCallback((next: string | null) => {
    if (
      next === "note" ||
      next === "tip" ||
      next === "warning" ||
      next === "important"
    ) {
      setIntent(next)
    }
  })

  const handleTitleChange = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setTitle(event.target.value)
    },
  )

  const handleBodyChange = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setBody(event.target.value)
    },
  )

  const insertCallout = useEventCallback(() => {
    editor.update(() => {
      $insertNodes([
        createCalloutNode(
          intent,
          title.trim(),
          body.trim() || "Editorial callout note.",
        ),
      ])
    })
    setTitle("")
    setBody("")
    setOpen(false)
    editor.focus()
  })

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            aria-label="Insert callout"
            title="Insert callout"
          />
        }
      >
        <InfoIcon size={15} aria-hidden />
      </PopoverTrigger>
      <PopoverPopup align="end">
        <Box render={<div {...stylex.props(styles.popoverBody)} />}>
          <Stack>
            <Label htmlFor="halo-rt-callout-title">Callout</Label>
            <Select value={intent} onValueChange={handleIntentChange}>
              <SelectTrigger size="sm" aria-label="Callout intent">
                <SelectValue>{calloutLabels.get(intent) ?? "Note"}</SelectValue>
              </SelectTrigger>
              <SelectPopup>
                <SelectItem value="note">Note</SelectItem>
                <SelectItem value="tip">Tip</SelectItem>
                <SelectItem value="warning">Warning</SelectItem>
                <SelectItem value="important">Important</SelectItem>
              </SelectPopup>
            </Select>
            <Input
              id="halo-rt-callout-title"
              size="sm"
              value={title}
              placeholder="Optional heading"
              onChange={handleTitleChange}
            />
            <Input
              size="sm"
              value={body}
              placeholder="Callout message"
              onChange={handleBodyChange}
            />
            <Button type="button" size="sm" onClick={insertCallout}>
              Insert callout
            </Button>
          </Stack>
        </Box>
      </PopoverPopup>
    </Popover>
  )
}

export function FootnotePopoverControl() {
  const [editor] = useLexicalComposerContext()
  const [open, setOpen] = useState(false)
  const [noteId, setNoteId] = useState("fn1")
  const [noteText, setNoteText] = useState("")

  const handleIdChange = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setNoteId(event.target.value)
    },
  )

  const handleTextChange = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setNoteText(event.target.value)
    },
  )

  const insertFootnote = useEventCallback(() => {
    const cleanId = noteId.trim().replace(/[^A-Za-z0-9_-]/g, "")
    const cleanText = noteText.trim()

    if (cleanId.length === 0 || cleanText.length === 0) return

    editor.update(() => {
      $insertNodes([createFootnoteNode(cleanId, cleanText)])
    })
    setNoteText("")
    setOpen(false)
    editor.focus()
  })

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            aria-label="Insert footnote"
            title="Insert footnote"
          />
        }
      >
        <BookmarkIcon size={15} aria-hidden />
      </PopoverTrigger>
      <PopoverPopup align="end">
        <Box render={<div {...stylex.props(styles.popoverBody)} />}>
          <Stack>
            <Label htmlFor="halo-rt-footnote-id">Footnote</Label>
            <Input
              id="halo-rt-footnote-id"
              size="sm"
              value={noteId}
              placeholder="Note ID (e.g. fn1)"
              onChange={handleIdChange}
            />
            <Input
              size="sm"
              value={noteText}
              placeholder="Footnote explanation"
              onChange={handleTextChange}
            />
            <Button type="button" size="sm" onClick={insertFootnote}>
              Insert footnote
            </Button>
          </Stack>
        </Box>
      </PopoverPopup>
    </Popover>
  )
}

export function EmbedPopoverControl() {
  const [editor] = useLexicalComposerContext()
  const [open, setOpen] = useState(false)
  const [url, setUrl] = useState("")
  const [title, setTitle] = useState("")
  const [error, setError] = useState("")

  const handleUrlChange = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setUrl(event.target.value)
      setError("")
    },
  )

  const handleTitleChange = useEventCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      setTitle(event.target.value)
    },
  )

  const insertEmbed = useEventCallback(() => {
    const parsed = parseEmbedURL(url)

    if (!parsed) {
      setError("Enter an approved YouTube or Vimeo URL.")

      return
    }

    editor.update(() => {
      $insertNodes([
        createEmbedNode(
          parsed.provider,
          parsed.embedId,
          title.trim(),
          parsed.startSeconds,
        ),
      ])
    })
    setUrl("")
    setTitle("")
    setError("")
    setOpen(false)
    editor.focus()
  })

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            aria-label="Insert approved video embed"
            title="Insert YouTube or Vimeo embed"
          />
        }
      >
        <VideoIcon size={15} aria-hidden />
      </PopoverTrigger>
      <PopoverPopup align="end">
        <Box render={<div {...stylex.props(styles.popoverBody)} />}>
          <Stack>
            <Label htmlFor="halo-rt-embed-url">Video URL</Label>
            <Input
              id="halo-rt-embed-url"
              size="sm"
              value={url}
              placeholder="https://www.youtube.com/watch?v=..."
              onChange={handleUrlChange}
            />
            <Input
              size="sm"
              value={title}
              placeholder="Accessible video title"
              onChange={handleTitleChange}
            />
            {error.length > 0 && (
              <Text size="small" tone="destructive">
                {error}
              </Text>
            )}
            <Button type="button" size="sm" onClick={insertEmbed}>
              Insert embed
            </Button>
          </Stack>
        </Box>
      </PopoverPopup>
    </Popover>
  )
}

export function ImagePopoverControl({
  mediaAssets,
}: {
  mediaAssets: MediaAsset[]
}) {
  const [editor] = useLexicalComposerContext()
  const [open, setOpen] = useState(false)
  const images = mediaAssets.filter((asset) => asset.isImage)

  const [selected, setSelected] = useState<MediaAsset[]>([])
  const order = new Map(selected.map((asset, index) => [asset.id, index + 1]))

  const changeOpen = useEventCallback((next: boolean) => {
    setOpen(next)
    setSelected([])
  })

  const cancel = useEventCallback(() => {
    changeOpen(false)
    editor.focus()
  })

  const pickImage = useEventCallback((asset: MediaAsset) => {
    setSelected((current) =>
      current.some((item) => item.id === asset.id)
        ? current.filter((item) => item.id !== asset.id)
        : [...current, asset],
    )
  })

  const insertImages = useEventCallback(() => {
    if (!selected.length) return
    editor.update(() => {
      $insertNodes(
        selected.map((asset) =>
          createImageNode(asset.id, asset.altText || asset.name, asset.caption),
        ),
      )
    })
    cancel()
  })

  return (
    <Popover open={open} onOpenChange={changeOpen}>
      <PopoverTrigger
        render={
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            aria-label="Insert image from media library"
            title="Insert image"
          />
        }
      >
        <ImageIcon size={15} aria-hidden />
      </PopoverTrigger>
      <PopoverPopup align="end">
        <Box render={<div {...stylex.props(styles.popoverBody)} />}>
          <Stack>
            <Text variant="label" size="small">
              Media library images
            </Text>
            {images.length > 0 ? (
              <Box render={<div {...stylex.props(styles.imageList)} />}>
                {images.map((asset) => (
                  <ImagePickerItem
                    key={asset.id}
                    asset={asset}
                    order={order.get(asset.id)}
                    onPick={pickImage}
                  />
                ))}
              </Box>
            ) : (
              <Text size="small" tone="muted">
                No images uploaded yet.{" "}
                <Link href="/dashboard/media">Open Media library</Link>
              </Text>
            )}
            <HStack>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={cancel}
              >
                Cancel
              </Button>
              <Button
                type="button"
                size="sm"
                disabled={selected.length === 0}
                onClick={insertImages}
              >
                Insert selected images
              </Button>
            </HStack>
          </Stack>
        </Box>
      </PopoverPopup>
    </Popover>
  )
}

export function ImagePickerItem({
  order,
  asset,
  onPick,
}: {
  asset: MediaAsset
  order?: number
  onPick: (asset: MediaAsset) => void
}) {
  const handleClick = useEventCallback(() => onPick(asset))

  return (
    <Button
      type="button"
      size="sm"
      variant="ghost"
      onClick={handleClick}
      aria-pressed={order !== undefined}
      render={<button {...stylex.props(styles.imageOption)} />}
    >
      {order !== undefined && <Text>{order}</Text>}
      <img
        src={asset.url}
        alt={asset.altText.length > 0 ? asset.altText : asset.name}
        width={32}
        height={32}
        {...stylex.props(styles.thumb)}
      />
      <Box render={<span {...stylex.props(styles.imageName)} />}>
        {asset.name}
      </Box>
    </Button>
  )
}

const styles = stylex.create({
  controls: {
    display: "contents",
    border: 0,
    margin: 0,
    padding: 0,
    minInlineSize: 0,
  },
  toolbar: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: `calc(${tokens["--spacing"]} * 1.5)`,
    backgroundColor: tokens["--muted"],
    borderBlockEndColor: tokens["--border"],
    borderBlockEndStyle: "solid",
    borderBlockEndWidth: 1,
    paddingBlock: `calc(${tokens["--spacing"]} * 1.5)`,
    paddingInline: `calc(${tokens["--spacing"]} * 2)`,
  },
  group: {
    display: "inline-flex",
    flexWrap: "wrap",
    minInlineSize: 0,
    alignItems: "center",
    gap: "2px",
  },
  divider: {
    display: "inline-block",
    inlineSize: "1px",
    blockSize: "1.25rem",
    backgroundColor: tokens["--border"],
    marginInline: `calc(${tokens["--spacing"]} * 0.5)`,
  },
  blockSelect: {
    inlineSize: "9.25rem",
  },
  popoverBody: {
    inlineSize: "min(20rem, 80vw)",
  },
  imageList: {
    display: "grid",
    gap: `calc(${tokens["--spacing"]} * 1)`,
    maxBlockSize: "14rem",
    overflowY: "auto",
  },
  imageOption: {
    justifyContent: "flex-start",
    inlineSize: "100%",
  },
  thumb: {
    inlineSize: "2rem",
    blockSize: "2rem",
    objectFit: "cover",
    borderRadius: tokens["--radius-sm"],
    borderColor: tokens["--border"],
    borderStyle: "solid",
    borderWidth: 1,
    flexShrink: 0,
  },
  imageName: {
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
})
