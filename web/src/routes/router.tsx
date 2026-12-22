import type { ComponentType } from 'react'
import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '../layouts/AppLayout'
import { AccountPage } from '../pages/AccountPage'
import { EventDetailPage } from '../pages/EventDetailPage'
import { EventsPage } from '../pages/EventsPage'
import { HomePage } from '../pages/HomePage'
import { MapPage } from '../pages/MapPage'
import { NotFoundPage } from '../pages/NotFoundPage'
import { PlayersPage } from '../pages/PlayersPage'
import { RouteErrorPage } from '../pages/RouteErrorPage'
import { ScreenshotsPage } from '../pages/ScreenshotsPage'
import { StoriesPage } from '../pages/StoriesPage'
import { StoryDetailPage } from '../pages/StoryDetailPage'

function lazyPage(load: () => Promise<ComponentType>) {
  // Warm the chunk after the first page has loaded so navigating to it stays instant.
  window.addEventListener('load', () => void load().catch(() => {}))
  return {
    lazy: async () => ({ Component: await load() }),
    hydrateFallbackElement: <></>,
  }
}

const storyEditor = lazyPage(
  async () => (await import('../pages/StoryEditorPage')).StoryEditorPage,
)
const eventEditor = lazyPage(
  async () => (await import('../pages/EventEditorPage')).EventEditorPage,
)

export const router = createBrowserRouter([
  {
    element: <AppLayout />,
    errorElement: <RouteErrorPage />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'account', element: <AccountPage /> },
      {
        path: 'admin',
        ...lazyPage(async () => (await import('../pages/AdminPage')).AdminPage),
      },
      { path: 'map', element: <MapPage /> },
      { path: 'players', element: <PlayersPage /> },
      { path: 'stories', element: <StoriesPage /> },
      { path: 'stories/new', ...storyEditor },
      { path: 'stories/:slug', element: <StoryDetailPage /> },
      { path: 'stories/:slug/edit', ...storyEditor },
      { path: 'events', element: <EventsPage /> },
      { path: 'events/new', ...eventEditor },
      { path: 'events/:slug', element: <EventDetailPage /> },
      { path: 'events/:slug/edit', ...eventEditor },
      { path: 'screenshots', element: <ScreenshotsPage /> },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
])
