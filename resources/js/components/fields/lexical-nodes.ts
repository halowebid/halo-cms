import type {
  DOMConversionMap,
  DOMExportOutput,
  EditorConfig,
  Klass,
  LexicalNode,
  NodeKey,
  SerializedLexicalNode,
  Spread,
} from "lexical"
import type { ReactElement } from "react"

import { CodeHighlightNode, CodeNode } from "@lexical/code"
import { LinkNode } from "@lexical/link"
import { ListItemNode, ListNode } from "@lexical/list"
import { HeadingNode, QuoteNode } from "@lexical/rich-text"
import { TableCellNode, TableNode, TableRowNode } from "@lexical/table"
import { DecoratorNode } from "lexical"
import { createElement } from "react"

import type { FieldValue } from "@/types/content"

import { isString } from "@/lib/stylex"

export type SerializedImageNode = Spread<
  {
    assetId: string
    alt: string
    caption: string
  },
  SerializedLexicalNode
>

export class ImageNode extends DecoratorNode<ReactElement> {
  __assetId: string
  __alt: string
  __caption: string

  static getType(): string {
    return "image"
  }

  static clone(node: ImageNode): ImageNode {
    return new ImageNode(node.__assetId, node.__alt, node.__caption, node.__key)
  }

  static importJSON(serializedNode: SerializedImageNode): ImageNode {
    return new ImageNode(
      serializedNode.assetId,
      serializedNode.alt,
      serializedNode.caption,
    )
  }

  static importDOM(): DOMConversionMap | null {
    return null
  }

  constructor(assetId: string, alt = "", caption = "", key?: NodeKey) {
    super(key)
    this.__assetId = assetId
    this.__alt = alt
    this.__caption = caption
  }

  exportJSON(): SerializedImageNode {
    return {
      type: "image",
      version: 1,
      assetId: this.__assetId,
      alt: this.__alt,
      caption: this.__caption,
    }
  }

  exportDOM(): DOMExportOutput {
    const img = document.createElement("img")

    img.setAttribute("src", `/dashboard/media/assets/${this.__assetId}/file`)
    img.setAttribute("alt", this.__alt)

    return { element: img }
  }

  createDOM(_config: EditorConfig): HTMLElement {
    const figure = document.createElement("figure")

    figure.style.margin = "0.75rem 0"

    return figure
  }

  updateDOM(): false {
    return false
  }

  decorate(): ReactElement {
    const src = `/dashboard/media/assets/${this.__assetId}/file`

    const img = createElement("img", {
      src,
      alt: this.__alt,
      style: { maxWidth: "100%", height: "auto", borderRadius: "0.375rem" },
    })

    if (this.__caption.length > 0) {
      return createElement(
        "span",
        null,
        img,
        createElement("figcaption", null, this.__caption),
      )
    }

    return img
  }
}

export function createImageNode(
  assetId: string,
  alt: string,
  caption = "",
): ImageNode {
  return new ImageNode(assetId, alt, caption)
}

export const compactNodes: Klass<LexicalNode>[] = [LinkNode]

export const articleNodes: Klass<LexicalNode>[] = [
  HeadingNode,
  QuoteNode,
  ListNode,
  ListItemNode,
  LinkNode,
  CodeNode,
  CodeHighlightNode,
  TableNode,
  TableRowNode,
  TableCellNode,
  ImageNode,
]

export function nodesForPreset(
  preset: "compact" | "article" | "page",
): Klass<LexicalNode>[] {
  return preset === "compact" ? compactNodes : articleNodes
}

export function serializeInitialEditorState(
  value: FieldValue | undefined,
): string | undefined {
  if (!(value instanceof Object) || Array.isArray(value)) return undefined

  if (!("root" in value)) return undefined

  return JSON.stringify(value)
}

export function extractPlainWords(value: FieldValue | undefined): number {
  if (!(value instanceof Object) || Array.isArray(value)) return 0

  const stack: FieldValue[] = [value]
  let words = 0

  while (stack.length > 0) {
    const current = stack.pop()

    if (!current || !(current instanceof Object)) continue

    if (Array.isArray(current)) {
      for (const item of current) stack.push(item)

      continue
    }

    const text = current.text

    if (isString(text)) {
      const trimmed = text.trim()

      if (trimmed.length > 0) words += trimmed.split(/\s+/).length
    }

    const children = current.children

    if (Array.isArray(children)) {
      for (const child of children) stack.push(child)
    }

    if ("root" in current && current.root !== undefined) {
      stack.push(current.root)
    }
  }

  return words
}
