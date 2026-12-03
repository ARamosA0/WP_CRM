import { useState, type FormEvent } from 'react'
import { Link } from 'react-router'
import { AuthLayout, Field, FormAlert, SubmitButton } from './form'
import { messageFor } from './messages'
import { useRequestReset } from './useSession'

// The answer is the same whether the email has an account or not.
const SENT = 'Si el correo tiene una cuenta, te enviamos un enlace para cambiar tu contraseña.'

export function ForgotPasswordPage() {
  const [correo, setCorreo] = useState('')
  const [error, setError] = useState<string>()
  const request = useRequestReset()

  function submit(event: FormEvent) {
    event.preventDefault()
    if (request.isPending) return
    if (!correo.trim()) {
      setError('Ingresa tu correo')
      return
    }
    setError(undefined)
    request.mutate({ email: correo })
  }

  return (
    <AuthLayout title="Recupera tu contraseña">
      {request.isSuccess ? (
        <p role="status" className="text-lg">
          {SENT}
        </p>
      ) : (
        <form noValidate onSubmit={submit}>
          <FormAlert message={request.error ? messageFor(request.error.code) : null} />
          <Field label="Correo" type="email" value={correo} onChange={setCorreo} error={error} autoComplete="email" />
          <SubmitButton pending={request.isPending}>Enviar enlace</SubmitButton>
        </form>
      )}
      <p className="mt-5 text-center">
        <Link to="/ingresar" className="text-anil inline-flex min-h-11 items-center underline underline-offset-4">
          Volver a ingresar
        </Link>
      </p>
    </AuthLayout>
  )
}
