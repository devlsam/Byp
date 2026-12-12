import React from 'react'
import ReactDOM from 'react-dom/client'
import App from './App'
import { DeveloperLogsWindow } from './components/DeveloperLogsWindow'
import { ErrorBoundary } from './components/ErrorBoundary'
import './index.css'

const isDevLogsWindow =
  new URLSearchParams(window.location.search).get('window') === 'devlogs';

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>
    <ErrorBoundary>
      {isDevLogsWindow ? <DeveloperLogsWindow /> : <App />}
    </ErrorBoundary>
  </React.StrictMode>,
)
