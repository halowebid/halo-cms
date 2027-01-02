import type { MediaAsset } from "@/types/content"

export type MarkdownCommand =
  | "bold"
  | "italic"
  | "underline"
  | "strike"
  | "link"
  | "code"
  | "quote"
  | "bullet"
  | "numbered"
  | `heading${number}`

export function formatMarkdown(
  source: string,
  selectionStart: number,
  selectionEnd: number,
  command: MarkdownCommand,
) {
  const inline = {
    bold: ["**", "**"],
    italic: ["_", "_"],
    underline: ["<u>", "</u>"],
    strike: ["~~", "~~"],
    link: ["[", "](link)"],
  }

  if (
    command === "bold" ||
    command === "italic" ||
    command === "underline" ||
    command === "strike" ||
    command === "link"
  ) {
    const [before, after] = inline[command]
    const selected = source.slice(selectionStart, selectionEnd) || "word"

    return {
      start: selectionStart,
      end: selectionEnd,
      text: before + selected + after,
      selectionStart: before.length,
      selectionEnd: before.length + selected.length,
    }
  }

  const start =
    selectionStart === 0 ? 0 : source.lastIndexOf("\n", selectionStart - 1) + 1

  const lastSelected =
    selectionEnd > start && source[selectionEnd - 1] === "\n"
      ? selectionEnd - 1
      : selectionEnd

  const nextLine = source.indexOf("\n", lastSelected)
  const end = nextLine === -1 ? source.length : nextLine
  const selected = source.slice(start, end)

  if (command === "code") {
    const content = selected || "code"

    return {
      start,
      end,
      text: `\`\`\`\n${content}\n\`\`\``,
      selectionStart: 4,
      selectionEnd: 4 + content.length,
    }
  }

  const text = selected
    .split("\n")
    .map((line, index) => {
      if (command === "numbered") return `${index + 1}. ${line}`

      if (command === "bullet") return `- ${line}`

      if (command === "quote") return `> ${line}`

      return `${"#".repeat(Number(command.slice(7)))} ${line}`
    })
    .join("\n")

  return { start, end, text, selectionStart: 0, selectionEnd: text.length }
}

export function continueMarkdownList(source: string, cursor: number) {
  const start = cursor === 0 ? 0 : source.lastIndexOf("\n", cursor - 1) + 1
  const nextLine = source.indexOf("\n", cursor)
  const end = nextLine === -1 ? source.length : nextLine
  const line = source.slice(start, end)
  const match = /^(\s*)([-+*]|\d+[.)])\s+(.*)$/.exec(line)

  if (!match || cursor < start + match[1].length + match[2].length + 1)
    return null

  if (!match[3])
    return { start, end, text: "\n", selectionStart: 1, selectionEnd: 1 }

  const marker = /^\d/.test(match[2])
    ? `${Number.parseInt(match[2], 10) + 1}${match[2].slice(-1)}`
    : match[2]

  const text = `\n${match[1]}${marker} `

  return {
    start: cursor,
    end: cursor,
    text,
    selectionStart: text.length,
    selectionEnd: text.length,
  }
}

export function markdownMedia(
  source: string,
  start: number,
  end: number,
  asset: Pick<MediaAsset, "isImage" | "url" | "altText" | "name">,
) {
  const label = ((asset.isImage && asset.altText.trim()) || asset.name)
    .replaceAll(/\s+/gu, " ")
    .replaceAll(/[\\[\]`*_<>]/gu, "\\$&")

  const spaceBefore =
    start > 0 && /\S/u.test(source.charAt(start - 1)) ? " " : ""

  const spaceAfter = /\S/u.test(source.charAt(end)) ? " " : ""
  const prefix = spaceBefore + (asset.isImage ? "![" : "[")

  return {
    start,
    end,
    text: `${prefix}${label}](${asset.url})${spaceAfter}`,
    selectionStart: prefix.length,
    selectionEnd: prefix.length + label.length,
  }
}
