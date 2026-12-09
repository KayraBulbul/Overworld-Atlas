import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '../layouts/AppLayout'
import { AccountPage } from '../pages/AccountPage'
import { AdminPage } from '../pages/AdminPage'
import { EventDetailPage } from '../pages/EventDetailPage'
import { EventEditorPage } from '../pages/EventEditorPage'
import { EventsPage } from '../pages/EventsPage'
import { HomePage } from '../pages/HomePage'
import { MapPage } from '../pages/MapPage'
import { NotFoundPage } from '../pages/NotFoundPage'
import { PlayersPage } from '../pages/PlayersPage'
import { RouteErrorPage } from '../pages/RouteErrorPage'
import { ScreenshotsPage } from '../pages/ScreenshotsPage'
import { StoriesPage } from '../pages/StoriesPage'
import { StoryDetailPage } from '../pages/StoryDetailPage'
import { StoryEditorPage } from '../pages/StoryEditorPage'

export const router = createBrowserRouter([
  {
    element: <AppLayout />,
    errorElement: <RouteErrorPage />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'account', element: <AccountPage /> },
      { path: 'admin', element: <AdminPage /> },
      { path: 'map', element: <MapPage /> },
      { path: 'players', element: <PlayersPage /> },
      { path: 'stories', element: <StoriesPage /> },
      { path: 'stories/new', element: <StoryEditorPage /> },
      { path: 'stories/:slug', element: <StoryDetailPage /> },
      { path: 'stories/:slug/edit', element: <StoryEditorPage /> },
      { path: 'events', element: <EventsPage /> },
      { path: 'events/new', element: <EventEditorPage /> },
      { path: 'events/:slug', element: <EventDetailPage /> },
      { path: 'events/:slug/edit', element: <EventEditorPage /> },
      { path: 'screenshots', element: <ScreenshotsPage /> },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
])
