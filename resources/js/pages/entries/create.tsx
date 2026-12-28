import type { PostType } from "@/types/content"

import { EntryEditor } from "./editor"

export function CreateEntry({ postType }: { postType: PostType }) {
  return <EntryEditor postType={postType} />
}

export { CreateEntry as default }
