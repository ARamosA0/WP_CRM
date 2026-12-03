import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { AuthLayout, Field, FormAlert, SubmitButton } from './form'
import { runes } from './runes'
import { messageFor, messages } from './messages'
import { useConfirmReset } from './useSession'

// ResetPasswordPage is where the link of the recovery email lands
// (/restablecer?token=…).
export function ResetPasswordPage() {
  const [params] = useSearchParams()
  const token = params.get('token') ?? ''
  const [clave, setClave] = useState('')
  const [error, setError] = useState<string>()
  const confirm = useConfirmReset()
  const navigate = useNavigate()

  function submit(event: FormEvent) {
    event.preventDefault()
    if (confirm.isPending) return
    if (runes(clave) < 8) {
      setError(messages['auth.password_too_short'])
      return
    }
    setError(undefined)
    confirm.mutate({ token, password: clave }, { onSuccess: () => navigate('/ingresar', { state: { reset: true } }) })
  }

  return (
    <AuthLayout title="Elige una nueva contraseña">
      {token === '' ? (
        <p className="text-lg">{messages['auth.reset_invalid']}</p>
      ) : (
        <form noValidate onSubmit={submit}>
          <FormAlert message={confirm.error ? messageFor(confirm.error.code) : null} />
          <Field
            label="Nueva contraseña"
            type="password"
            value={clave}
            onChange={setClave}
            error={error}
            autoComplete="new-password"
          />
          <SubmitButton pending={confirm.isPending}>Guardar contraseña</SubmitButton>
        </form>
      )}
      <p className="mt-5 text-center">
        <Link to="/recuperar" className="text-anil inline-flex min-h-11 items-center underline underline-offset-4">
          Pedir un enlace nuevo
        </Link>
      </p>
    </AuthLayout>
  )
}
