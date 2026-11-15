import { useEffect, useState, type FormEvent } from 'react'
import { Link, NavLink, Outlet, useNavigate, useSearchParams } from 'react-router-dom'
import { useAuth } from '../auth/AuthContext'
import { PlayIcon } from './icons'
import styles from './Layout.module.scss'

export function Layout() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const urlQuery = params.get('q') ?? ''
  const [search, setSearch] = useState(urlQuery)

  useEffect(() => setSearch(urlQuery), [urlQuery])

  const onSearch = (e: FormEvent) => {
    e.preventDefault()
    const q = search.trim()
    navigate(q ? `/?q=${encodeURIComponent(q)}` : '/')
  }

  const navClass = ({ isActive }: { isActive: boolean }) => (isActive ? `${styles.link} ${styles.linkActive}` : styles.link)

  return (
    <>
      <header className={styles.header}>
        <div className={styles.inner}>
          <Link to="/" className={styles.logo} onClick={() => setSearch('')}>
            <span className={styles.logoMark}>
              <PlayIcon size={16} />
            </span>
            Поток
          </Link>

          <form className={styles.search} onSubmit={onSearch} role="search">
            <input
              type="search"
              placeholder="Поиск видео"
              aria-label="Поиск видео"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <button type="submit" aria-label="Найти">
              Найти
            </button>
          </form>

          <nav className={styles.nav}>
            {user ? (
              <>
                <NavLink to="/upload" className={navClass}>
                  Загрузить
                </NavLink>
                <NavLink to="/my" className={navClass}>
                  Мои видео
                </NavLink>
                <NavLink to="/history" className={navClass}>
                  История
                </NavLink>
                <span className={styles.user} title={user.email}>
                  {user.username}
                </span>
                <button
                  type="button"
                  className="btn btn--ghost"
                  onClick={() => {
                    void logout().then(() => navigate('/'))
                  }}
                >
                  Выйти
                </button>
              </>
            ) : (
              <>
                <NavLink to="/login" className={navClass}>
                  Войти
                </NavLink>
                <Link to="/register" className="btn">
                  Регистрация
                </Link>
              </>
            )}
          </nav>
        </div>
      </header>
      <main className={styles.main}>
        <Outlet />
      </main>
    </>
  )
}
