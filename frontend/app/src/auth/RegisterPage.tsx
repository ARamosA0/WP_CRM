import { useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router'
import { AuthLayout, Field, FormAlert, SelectField, SubmitButton } from './form'
import { runes } from './runes'
import { messageFor, messages } from './messages'
import { useSignUp } from './useSession'

const GIROS = [
  { value: 'zapateria', label: 'Zapatería' },
  { value: 'sastreria', label: 'Sastrería' },
  { value: 'bodega', label: 'Bodega' },
  { value: 'tienda', label: 'Tienda' },
  { value: 'otro', label: 'Otro' },
] as const

type Values = { negocio: string; giro: string; nombre: string; correo: string; clave: string }
type Errors = Partial<Record<keyof Values, string>>

function validate(v: Values): Errors {
  const e: Errors = {}
  if (!v.negocio.trim()) e.negocio = 'Ingresa el nombre de tu negocio'
  if (!v.giro) e.giro = 'Elige el giro de tu negocio'
  if (!v.nombre.trim()) e.nombre = 'Ingresa tu nombre'
  if (!v.correo.trim()) e.correo = 'Ingresa tu correo'
  if (!v.clave) e.clave = 'Ingresa una contraseña'
  else if (runes(v.clave) < 8) e.clave = messages['auth.password_too_short']
  return e
}

export function RegisterPage() {
  const [v, setV] = useState<Values>({ negocio: '', giro: '', nombre: '', correo: '', clave: '' })
  const [errors, setErrors] = useState<Errors>({})
  const signUp = useSignUp()
  const navigate = useNavigate()
  // Guards the request between the click and the re-render that disables
  // the button.
  const sending = useRef(false)
  const set = (k: keyof Values) => (value: string) => setV((prev) => ({ ...prev, [k]: value }))

  function submit(event: FormEvent) {
    event.preventDefault()
    if (sending.current) return
    const e = validate(v)
    setErrors(e)
    if (Object.keys(e).length > 0) return
    sending.current = true
    signUp.mutate(
      { business_name: v.negocio, business_type: v.giro, owner_name: v.nombre, email: v.correo, password: v.clave },
      {
        onSuccess: () => navigate('/hoy'),
        onSettled: () => {
          sending.current = false
        },
      },
    )
  }

  return (
    <AuthLayout title="Crea tu cuenta">
      <form noValidate onSubmit={submit}>
        <FormAlert message={signUp.error ? messageFor(signUp.error.code) : null} />
        <Field label="Nombre de tu negocio" value={v.negocio} onChange={set('negocio')} error={errors.negocio} autoComplete="organization" />
        <SelectField
          label="Giro"
          value={v.giro}
          onChange={set('giro')}
          error={errors.giro}
          placeholder="Elige el giro"
          options={GIROS}
        />
        <Field label="Tu nombre" value={v.nombre} onChange={set('nombre')} error={errors.nombre} autoComplete="name" />
        <Field label="Correo" type="email" value={v.correo} onChange={set('correo')} error={errors.correo} autoComplete="email" />
        <Field
          label="Contraseña"
          type="password"
          value={v.clave}
          onChange={set('clave')}
          error={errors.clave}
          autoComplete="new-password"
        />
        <SubmitButton pending={signUp.isPending}>Crear cuenta gratis</SubmitButton>
      </form>
      <p className="mt-5 text-center">
        <Link to="/ingresar" className="font-bold text-anil inline-flex min-h-11 items-center underline underline-offset-4">
          Ya tengo cuenta
        </Link>
      </p>
    </AuthLayout>
  )
}
