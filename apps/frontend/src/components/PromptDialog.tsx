import { useEffect, useRef, useState, type FormEvent, type InputHTMLAttributes, type ReactNode } from 'react'

// Stays open with the error if onSubmit fails.
export function PromptDialog({
  title,
  label,
  hint,
  initialValue = '',
  submitLabel,
  input,
  onSubmit,
  onClose,
}: {
  title: string
  label: string
  hint?: ReactNode
  initialValue?: string
  submitLabel: string
  input?: InputHTMLAttributes<HTMLInputElement>
  onSubmit: (value: string) => Promise<unknown>
  onClose: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const field = useRef<HTMLInputElement>(null)
  const [value, setValue] = useState(initialValue)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    dialog.current?.showModal()
    field.current?.select()
  }, [])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await onSubmit(value)
      onClose()
    } catch (err) {
      setError((err as Error).message)
      setBusy(false)
    }
  }

  return (
    <dialog ref={dialog} className="dialog prompt-dialog" onClose={onClose} aria-labelledby="prompt-title">
      <form onSubmit={submit} className="form">
        <h2 id="prompt-title">{title}</h2>
        <label>
          {label}
          <input ref={field} value={value} onChange={(e) => setValue(e.target.value)} required {...input} />
          {hint && <small className="muted">{hint}</small>}
        </label>
        {error && <p className="error">{error}</p>}
        <p className="actions">
          <button type="button" onClick={onClose}>
            Cancel
          </button>
          <button type="submit" className="primary" disabled={busy}>
            {busy ? 'Saving…' : submitLabel}
          </button>
        </p>
      </form>
    </dialog>
  )
}
