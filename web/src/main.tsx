import '@fontsource-variable/geist-mono'
import '@fontsource-variable/inter-tight'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'
import './state/install'
import { startFormHints } from './ui/formHints'
import './styles/app.css'
import './styles/brand.css'
import './styles/glass.css'
import './styles/nav.css'
import './styles/pages.css'
import './styles/settings.css'
import './styles/theme-change.css'
import './styles/board.css'
import './styles/vitals.css'
import './styles/timeline.css'
import './styles/alerts.css'
import './styles/firewall.css'
import './styles/logs.css'
import './styles/ups.css'
import './styles/websites.css'

startFormHints()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
