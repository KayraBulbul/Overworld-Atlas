import { useQueryClient } from '@tanstack/react-query'
import type { ComponentProps } from 'react'
import { Link } from 'react-router-dom'
import { storyQueryOptions } from './useStories'

type StoryLinkProps = Omit<ComponentProps<typeof Link>, 'to'> & { slug: string }

export function StoryLink({ slug, ...props }: StoryLinkProps) {
  const queryClient = useQueryClient()
  const prefetch = () => void queryClient.prefetchQuery(storyQueryOptions(slug))

  return (
    <Link
      to={`/stories/${encodeURIComponent(slug)}`}
      onMouseEnter={prefetch}
      onFocus={prefetch}
      {...props}
    />
  )
}
