import { useEffect, useRef, type FormEvent } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { PaginationNav } from '../components/content/PaginationNav'
import { usePlayers } from '../features/players/usePlayers'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { getServerStatusPresentation } from '../features/server-status/serverStatusPresentation'
import { useServerStatus } from '../features/server-status/useServerStatus'
import { parsePageParam } from '../api/pageParam'

const playersPageSize = 12

function normalizeUuid(value: string) {
  return value.replace(/-/g, '').toLowerCase()
}

export function PlayersPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const page = parsePageParam(searchParams.get('page'))
  const activeSearch = (searchParams.get('search') ?? '').trim()
  const searchInputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const input = searchInputRef.current
    if (input && input.value.trim() !== activeSearch) {
      input.value = activeSearch
    }
  }, [activeSearch])

  const playersQuery = usePlayers({
    page,
    pageSize: playersPageSize,
    search: activeSearch,
  })
  const statusQuery = useServerStatus()
  const status = getServerStatusPresentation(
    statusQuery.data,
    statusQuery.isPending
      ? 'loading'
      : statusQuery.isError && !statusQuery.data
        ? 'error'
        : 'success',
  )

  const confirmedOnlineUuids = new Set(
    status.confirmedPlayers.map((player) => normalizeUuid(player.uuid)),
  )
  const confirmedOnlineNames = new Set(
    status.confirmedPlayers.map((player) => player.username.toLowerCase()),
  )

  function updateParams(nextPage: number, nextSearch: string) {
    const next = new URLSearchParams()
    if (nextPage > 1) {
      next.set('page', String(nextPage))
    }
    const trimmed = nextSearch.trim()
    if (trimmed.length > 0) {
      next.set('search', trimmed)
    }
    setSearchParams(next, { preventScrollReset: true })
  }

  function handleSearchSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const raw = new FormData(event.currentTarget).get('search')
    updateParams(1, typeof raw === 'string' ? raw : '')
  }

  function handleClearSearch() {
    updateParams(1, '')
  }

  const players = playersQuery.data?.players ?? []
  const totalItems = playersQuery.data?.totalItems ?? 0
  const displayedPage = playersQuery.data?.page ?? page
  const pageOffset = (displayedPage - 1) * playersPageSize
  const isOutOfRangePage = players.length === 0 && page > 1

  return (
    <>
      <PageMasthead
        index="01"
        eyebrow="Player directory"
        title="People of the atlas"
        description="Registered community members recorded in the Overworld Atlas directory."
        note="Live online indicators appear only for players positively identified in the server's current status sample; absence from that sample does not mean someone is offline."
      />
      <section
        className="page-shell page-content"
        aria-label="Community player directory"
      >
        <div
          className="directory-status-banner"
          role="status"
          aria-busy={statusQuery.isPending ? true : undefined}
        >
          <p>
            <span
              className="status-pip"
              data-state={status.tone}
              aria-hidden="true"
            />
            {status.statusLabel}
          </p>
          <span>{status.statusDetail ?? status.reportedPlayerCount}</span>
        </div>

        <div className="directory-search">
          <form
            className="directory-search-form"
            role="search"
            onSubmit={handleSearchSubmit}
          >
            <label className="visually-hidden" htmlFor="player-search">
              Search players by Minecraft username
            </label>
            <input
              ref={searchInputRef}
              id="player-search"
              type="search"
              name="search"
              defaultValue={activeSearch}
              placeholder="Search Minecraft username..."
            />
            <button className="directory-search-button" type="submit">
              Search
            </button>
            {activeSearch.length > 0 ? (
              <button
                className="directory-search-clear"
                type="button"
                onClick={handleClearSearch}
              >
                Clear
              </button>
            ) : null}
          </form>
          {playersQuery.isSuccess && !playersQuery.isPlaceholderData ? (
            <span className="pagination-summary">
              {totalItems} {totalItems === 1 ? 'player' : 'players'}
              {activeSearch ? ` matching "${activeSearch}"` : ' recorded'}
            </span>
          ) : null}
        </div>

        {playersQuery.isPending ? (
          <ContentState
            kind="loading"
            title="Loading player directory"
            message="Fetching the persistent community roster."
          />
        ) : playersQuery.isError && !playersQuery.data ? (
          <ContentState
            kind="error"
            title="Unable to load player directory"
            message="We could not reach the player directory right now. Please try again."
            actionLabel="Try again"
            onAction={() => void playersQuery.refetch()}
          />
        ) : isOutOfRangePage ? (
          <div className="archive-empty" role="status">
            <p className="eyebrow">Directory status</p>
            <strong>Page {page} is out of range</strong>
            <p>
              There are no player entries on this page. Return to the first page
              of the directory.
            </p>
            <button
              className="content-state-action"
              type="button"
              onClick={() => updateParams(1, activeSearch)}
            >
              Return to page 1
            </button>
          </div>
        ) : players.length === 0 ? (
          <div className="archive-empty" role="status">
            <p className="eyebrow">Directory status</p>
            <strong>
              {activeSearch
                ? 'No matching players found'
                : 'No players recorded yet'}
            </strong>
            <p>
              {activeSearch
                ? `No community profiles matched "${activeSearch}". Try a different username or clear the search filter.`
                : 'Community profiles will appear here as members are added to the Overworld Atlas directory.'}
            </p>
            {activeSearch ? (
              <button
                className="content-state-action"
                type="button"
                onClick={handleClearSearch}
              >
                Clear search
              </button>
            ) : null}
          </div>
        ) : (
          <>
            <div className="player-ledger">
              {players.map((player, index) => {
                const isConfirmedOnline =
                  confirmedOnlineUuids.has(normalizeUuid(player.minecraftId)) ||
                  confirmedOnlineNames.has(player.username.toLowerCase())

                return (
                  <article
                    className="player-record"
                    data-testid="player-record"
                    key={player.minecraftId}
                  >
                    <span className="record-number" aria-hidden="true">
                      {String(pageOffset + index + 1).padStart(2, '0')}
                    </span>
                    <PlayerHead uuid={player.minecraftId} size="large" />
                    <div className="player-identity">
                      <h2>{player.username}</h2>
                      <p>
                        {isConfirmedOnline
                          ? 'Confirmed in the live server sample'
                          : 'Overworld Atlas community profile'}
                      </p>
                    </div>
                    {isConfirmedOnline ? (
                      <p className="player-presence">Online now</p>
                    ) : (
                      <p className="player-directory-role">Directory member</p>
                    )}
                  </article>
                )
              })}
            </div>

            <PaginationNav
              meta={playersQuery.data}
              onPageChange={(nextPage) => updateParams(nextPage, activeSearch)}
              label="Player directory pagination"
            />
          </>
        )}
      </section>
    </>
  )
}
