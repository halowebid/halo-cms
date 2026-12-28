import type { ReactNode } from "react"

import { router } from "@inertiajs/react"

import { Box } from "@/components/ui/box"
import { useEventCallback } from "@/hooks/use-event-callback"

export function UnsavedChanges({
  dirty,
  children,
}: {
  dirty: boolean
  children: ReactNode
}) {
  const confirmNavigation = useEventCallback(
    () => !dirty || window.confirm("Discard unsaved changes?"),
  )

  const warnBeforeUnload = useEventCallback((event: BeforeUnloadEvent) => {
    if (dirty) event.preventDefault()
  })

  const attach = useEventCallback((node: HTMLDivElement | null) => {
    if (!node) return
    window.addEventListener("beforeunload", warnBeforeUnload)

    const remove = router.on("before", (event) => {
      if (event.detail.visit.method === "get" && !confirmNavigation())
        event.preventDefault()
    })

    return () => {
      window.removeEventListener("beforeunload", warnBeforeUnload)
      remove()
    }
  })

  return <Box ref={attach}>{children}</Box>
}
