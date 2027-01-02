type MarkdownPart =
  | string
  | { label: string; href: string }
  | { strong: string }

function strongParts(text: string): MarkdownPart[] {
  const parts: MarkdownPart[] = []
  let start = 0

  while (start < text.length) {
    const open = text.indexOf("**", start)

    if (open === -1) break

    const close = text.indexOf("**", open + 2)

    if (close === -1) break

    if (close === open + 2) {
      if (open > start) parts.push(text.slice(start, open))
      parts.push("****")
    } else {
      if (open > start) parts.push(text.slice(start, open))
      parts.push({ strong: text.slice(open + 2, close) })
    }

    start = close + 2
  }

  if (start < text.length || parts.length === 0) parts.push(text.slice(start))

  return parts
}

export function markdownLines(source: string) {
  let fence = ""

  return source.split("\n").map((line) => {
    const marker = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(line)

    if (fence || marker) {
      if (!fence && marker) fence = marker[1]
      else if (marker?.[1].startsWith(fence) && !marker[2].trim()) fence = ""

      return { heading: 0, parts: [line] }
    }

    const match = /^(#{1,6})\s+(.+)$/.exec(line)
    const heading = match ? match[1].length : 0
    const text = match ? match[2] : line
    const parts: MarkdownPart[] = []
    let start = 0

    for (const link of text.matchAll(/\[([^\][\n]+)\]\(([^\s()]*)\)/g)) {
      const href = link[2]

      if (!/^(https?:\/\/|mailto:|\/(?![/\\])|#)/i.test(href)) continue

      if (link.index > start)
        parts.push(...strongParts(text.slice(start, link.index)))
      parts.push({ label: link[1], href })
      start = link.index + link[0].length
    }

    if (start < text.length || parts.length === 0) {
      parts.push(...strongParts(text.slice(start)))
    }

    return { heading, parts }
  })
}
