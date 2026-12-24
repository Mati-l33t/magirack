import { Component } from 'react'
import type { ReactNode } from 'react'
import { useConsoleScreen } from '../state/consoleScreen'

/** Keeps the rest of the app working when the browser cannot show 3D. */
export class SceneBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  componentDidCatch() {
    useConsoleScreen.setState({ failed: true })
  }

  render() {
    return this.state.failed ? <p className="loading no-rack">This browser cannot show the 3D rack.</p> : this.props.children
  }
}
