import { useInstall } from '../../state/install'

/** iPads call themselves Macs, but only they have a touch screen. */
const isApple = /iPhone|iPad/.test(navigator.userAgent) || (/Macintosh/.test(navigator.userAgent) && navigator.maxTouchPoints > 1)

function Instructions() {
  const { event, installed, install } = useInstall()
  if (installed) return <p>MagiRack is installed on this device.</p>
  if (event) {
    return (
      <button type="button" className="button primary install" onClick={install}>
        Install MagiRack
      </button>
    )
  }
  if (isApple) return <p>In Safari, tap Share and then Add to Home Screen.</p>
  if (!window.isSecureContext) {
    return (
      <p>
        Browsers only install apps from an HTTPS address. Put a reverse proxy with a certificate in front of MagiRack, open that address,
        and come back to this page.
      </p>
    )
  }
  return <p>Open the menu of your browser and choose Install app or Add to home screen.</p>
}

export function InstallSettings() {
  return (
    <div className="card">
      <Instructions />
    </div>
  )
}
