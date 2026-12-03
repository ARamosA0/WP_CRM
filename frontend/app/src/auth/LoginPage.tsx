import { useRef, useState, type FormEvent } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import { AuthLayout, Field, FormAlert, SubmitButton } from './form'
import { messageFor } from './messages'
import { useLogin } from './useSession'

type Errors = { correo?: string; clave?: string }

export function LoginPage() {
  const [correo, setCorreo] = useState('')
  const [clave, setClave] = useState('')
  const [errors, setErrors] = useState<Errors>({})
  const login = useLogin()
  const navigate = useNavigate()
  const location = useLocation()
  const sending = useRef(false)
  // ResetPasswordPage comes here after a new password is saved.
  const reset = (location.state as { reset?: boolean } | null)?.reset === true

  function submit(event: FormEvent) {
    event.preventDefault()
    if (sending.current) return
    const e: Errors = {}
    if (!correo.trim()) e.correo = 'Ingresa tu correo'
    if (!clave) e.clave = 'Ingresa tu contraseña'
    setErrors(e)
    if (e.correo || e.clave) return
    sending.current = true
    login.mutate(
      { email: correo, password: clave },
      {
        onSuccess: () => navigate('/hoy'),
        onSettled: () => {
          sending.current = false
        },
      },
    )
  }

  return (
    <AuthLayout title="Ingresa a tu negocio">
      {reset && <p className="mb-4 font-bold text-verde">Listo. Ingresa con tu nueva contraseña.</p>}
      <form noValidate onSubmit={submit}>
        <FormAlert message={login.error ? messageFor(login.error.code) : null} />
        <Field label="Correo" type="email" value={correo} onChange={setCorreo} error={errors.correo} autoComplete="email" />
        <Field
          label="Contraseña"
          type="password"
          value={clave}
          onChange={setClave}
          error={errors.clave}
          autoComplete="current-password"
        />
        <SubmitButton pending={login.isPending}>Ingresar</SubmitButton>
      </form>
      <p className="mt-5 flex flex-col items-center gap-3">
        <Link to="/recuperar" className="text-anil inline-flex min-h-11 items-center underline underline-offset-4">
          Olvidé mi contraseña
        </Link>
        <Link to="/registro" className="font-bold text-anil inline-flex min-h-11 items-center underline underline-offset-4">
          Crear cuenta gratis
        </Link>
      </p>
    </AuthLayout>
  )
}
