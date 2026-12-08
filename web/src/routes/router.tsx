import { createBrowserRouter } from 'react-router-dom'
import { AppLayout } from '../layouts/AppLayout'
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

export const router = createBrowserRouter([
  {
    element: <AppLayout />,
    errorElement: <RouteErrorPage />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'map', element: <MapPage /> },
      { path: 'players', element: <PlayersPage /> },
      { path: 'stories', element: <StoriesPage /> },
      { path: 'stories/:slug', element: <StoryDetailPage /> },
      { path: 'events', element: <EventsPage /> },
      { path: 'events/:slug', element: <EventDetailPage /> },
      { path: 'screenshots', element: <ScreenshotsPage /> },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
])
