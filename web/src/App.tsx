import { BrowserRouter, Link, Route, Routes } from 'react-router-dom'
import { AuthProvider } from './auth/AuthContext'
import { Layout } from './components/Layout'
import { RequireAuth } from './components/RequireAuth'
import { AuthPage } from './pages/AuthPage'
import { HistoryPage } from './pages/HistoryPage'
import { HomePage } from './pages/HomePage'
import { MyVideosPage } from './pages/MyVideosPage'
import { UploadPage } from './pages/UploadPage'
import { WatchPage } from './pages/WatchPage'

function NotFound() {
  return (
    <p className="empty">
      Страница не найдена. <Link to="/">На главную</Link>
    </p>
  )
}

export function App() {
  return (
    <BrowserRouter>
      <AuthProvider>
        <Routes>
          <Route element={<Layout />}>
            <Route index element={<HomePage />} />
            <Route path="watch/:id" element={<WatchPage />} />
            <Route path="login" element={<AuthPage key="login" mode="login" />} />
            <Route path="register" element={<AuthPage key="register" mode="register" />} />
            <Route element={<RequireAuth />}>
              <Route path="upload" element={<UploadPage />} />
              <Route path="my" element={<MyVideosPage />} />
              <Route path="history" element={<HistoryPage />} />
            </Route>
            <Route path="*" element={<NotFound />} />
          </Route>
        </Routes>
      </AuthProvider>
    </BrowserRouter>
  )
}
