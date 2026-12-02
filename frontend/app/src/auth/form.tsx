import { useId, type ReactNode } from 'react'

// AuthLayout frames the public pages: the brand's sign on top and one white
// sheet with the form on the paper background.
export function AuthLayout({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="min-h-dvh">
      <header className="bg-amarillo px-4 pt-[calc(1rem+env(safe-area-inset-top))] pb-3">
        <p className="mx-auto max-w-md font-letrero text-2xl text-anil uppercase">Casero</p>
      </header>
      <main className="px-4 py-6">
        <div className="mx-auto max-w-md rounded-hoja bg-blanco px-5 py-6">
          <h1 className="mb-5 text-xl font-bold">{title}</h1>
          {children}
        </div>
      </main>
    </div>
  )
}

const control =
  'mt-1 block min-h-11 w-full rounded-control border border-borde bg-blanco px-3 text-base text-tinta aria-invalid:border-rojo'

type FieldProps = {
  label: string
  error?: string | undefined
  value: string
  onChange: (value: string) => void
  type?: 'text' | 'email' | 'password'
  autoComplete?: string
}

// Field is a labeled input whose error, when there is one, is part of its
// accessible description.
export function Field({ label, error, value, onChange, type = 'text', autoComplete }: FieldProps) {
  const id = useId()
  const errorId = `${id}-error`
  return (
    <div className="mb-4">
      <label htmlFor={id} className="font-bold">
        {label}
      </label>
      <input
        id={id}
        type={type}
        value={value}
        autoComplete={autoComplete}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
        className={control}
      />
      {error && (
        <p id={errorId} className="mt-1 text-rojo">
          {error}
        </p>
      )}
    </div>
  )
}

type SelectFieldProps = {
  label: string
  error?: string | undefined
  value: string
  onChange: (value: string) => void
  placeholder: string
  options: ReadonlyArray<{ value: string; label: string }>
}

export function SelectField({ label, error, value, onChange, placeholder, options }: SelectFieldProps) {
  const id = useId()
  const errorId = `${id}-error`
  return (
    <div className="mb-4">
      <label htmlFor={id} className="font-bold">
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
        className={control}
      >
        <option value="">{placeholder}</option>
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
      {error && (
        <p id={errorId} className="mt-1 text-rojo">
          {error}
        </p>
      )}
    </div>
  )
}

// FormAlert is the live region for what the server said.
export function FormAlert({ message }: { message: string | null }) {
  return (
    <div role="alert" className="empty:hidden">
      {message && <p className="mb-4 rounded-control bg-blanco text-rojo">{message}</p>}
    </div>
  )
}

export function SubmitButton({ children, pending }: { children: ReactNode; pending: boolean }) {
  return (
    <button
      type="submit"
      disabled={pending}
      className="min-h-12 w-full rounded-control bg-anil px-5 text-base font-bold text-blanco disabled:opacity-70"
    >
      {children}
    </button>
  )
}
