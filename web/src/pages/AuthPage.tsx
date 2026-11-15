import { useState, type FormEvent } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth/AuthContext'
import { errorMessage } from '../lib/format'
import styles from './Form.module.scss'

export function AuthPage({ mode }: { mode: 'login' | 'register' }) {
  const { user, login, register } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const from = (location.state as { from?: string } | null)?.from ?? '/'

  const [email, setEmail] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  if (user) return <Navigate to={from} replace />

  const isRegister = mode === 'register'

  const onSubmit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setError(null)
    try {
      if (isRegister) await register(email.trim(), username.trim(), password)
      else await login(email.trim(), password)
      navigate(from, { replace: true })
    } catch (err) {
      setError(errorMessage(err))
      setPending(false)
    }
  }

  return (
    <form className={styles.form} onSubmit={(e) => void onSubmit(e)}>
      <h1 className="page-title">{isRegister ? 'Регистрация' : 'Вход'}</h1>
      {error && <p className="alert">{error}</p>}

      <div className="field">
        <label htmlFor="email">E-mail</label>
        <input id="email" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} />
      </div>

      {isRegister && (
        <div className="field">
          <label htmlFor="username">Имя пользователя</label>
          <input
            id="username"
            autoComplete="username"
            required
            minLength={3}
            maxLength={32}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </div>
      )}

      <div className="field">
        <label htmlFor="password">Пароль{isRegister && ' (от 8 символов)'}</label>
        <input
          id="password"
          type="password"
          autoComplete={isRegister ? 'new-password' : 'current-password'}
          required
          minLength={isRegister ? 8 : undefined}
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
      </div>

      <button type="submit" className="btn" disabled={pending}>
        {pending ? 'Подождите…' : isRegister ? 'Зарегистрироваться' : 'Войти'}
      </button>

      <p className={styles.hint}>
        {isRegister ? (
          <>
            Уже есть аккаунт?{' '}
            <Link to="/login" state={location.state}>
              Войти
            </Link>
          </>
        ) : (
          <>
            Нет аккаунта?{' '}
            <Link to="/register" state={location.state}>
              Зарегистрироваться
            </Link>
          </>
        )}
      </p>
    </form>
  )
}
