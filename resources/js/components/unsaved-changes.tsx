import type { ReactNode } from "react"

import { router } from "@inertiajs/react"
import { useState, useRef } from "react"

import { Box } from "@/components/ui/box"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogPopup,
  DialogTitle,
  DialogDescription,
  DialogFooter,
  DialogPanel,
  DialogClose,
} from "@/components/ui/dialog"
import { useEventCallback } from "@/hooks/use-event-callback"

function allowVisit(approved: { current: boolean }, visit: () => void) {
  approved.current = true

  try {
    visit()
  } finally {
    approved.current = false
  }
}

export function UnsavedChanges({
  dirty,
  children,
}: {
  dirty: boolean
  children: ReactNode
}) {
  const [resume, setResume] = useState<(() => void) | null>(null)
  const approved = useRef(false)

  const cancel = useEventCallback(() => setResume(null))

  const hasChanges = useEventCallback(() => dirty)

  const warnBeforeUnload = useEventCallback((event: BeforeUnloadEvent) => {
    if (dirty) event.preventDefault()
  })

  const attach = useEventCallback((node: HTMLDivElement | null) => {
    if (!node) return
    window.addEventListener("beforeunload", warnBeforeUnload)

    const remove = router.on("before", (event) => {
      const visit = event.detail.visit

      if (
        !hasChanges() ||
        approved.current ||
        visit.method !== "get" ||
        visit.prefetch
      )
        return
      event.preventDefault()
      setResume(
        () => () => allowVisit(approved, () => router.visit(visit.url, visit)),
      )
    })

    return () => {
      window.removeEventListener("beforeunload", warnBeforeUnload)
      remove()
    }
  })

  return (
    <Box ref={attach}>
      {children}
      {resume && (
        <DiscardDialog
          title="Leave without saving?"
          description="You will lose your changes on this page."
          onCancel={cancel}
          onDiscard={resume}
        />
      )}
    </Box>
  )
}

export function DiscardDialog({
  title,
  description,
  onCancel,
  onDiscard,
}: {
  title: string
  description: string
  onCancel: () => void
  onDiscard: () => void
}) {
  const changeOpen = useEventCallback((open: boolean) => {
    if (!open) onCancel()
  })

  const discard = useEventCallback(() => {
    onCancel()
    onDiscard()
  })

  return (
    <Dialog open onOpenChange={changeOpen}>
      <DialogPopup frameTitle={<DialogTitle>{title}</DialogTitle>}>
        <DialogPanel>
          <DialogDescription>{description}</DialogDescription>
        </DialogPanel>
        <DialogFooter>
          <DialogClose render={<Button variant="outline" />}>
            Keep editing
          </DialogClose>
          <Button variant="destructive" onClick={discard}>
            Discard changes
          </Button>
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  )
}
