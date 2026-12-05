import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { CircleCheck, ExternalLink, Plus, RefreshCw, Search, Unlink } from 'lucide-react'
import { motion } from 'motion/react'
import { useState } from 'react'
import { errorMessage } from '@/api/errors'
import { Artwork } from '@/components/artwork'
import { BackButton } from '@/components/back-button'
import { ConfirmButton } from '@/components/confirm-button'
import { Notice } from '@/components/notice'
import { AddToFollowedSheet } from '@/components/playlists/add-to-followed'
import { ProviderIcon } from '@/components/provider-icon'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { artworkUrl } from '@/lib/browse'
import { addedByName, ago, followedChanged, followedQuery, unfollowPlaylist, type FollowedPlaylist, type FollowedSong } from '@/lib/followed'
import { easeOutExpo, fadeUp, stagger } from '@/lib/motion'
import { formatDuration } from '@/lib/now-playing'
import { toast } from '@/lib/toast'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/_app/_authed/followed/$followedId')({
  loader: ({ context, params }) => context.queryClient.prefetchQuery(followedQuery(params.followedId)),
  component: FollowedPage,
})

type Filter = 'all' | 'missing' | 'have'

/** A friends' Spotify playlist: which songs you have, and adding yours. */
function FollowedPage() {
  const { followedId } = Route.useParams()
  const playlist = useQuery(followedQuery(followedId))
  const [filter, setFilter] = useState<Filter>('all')
  const [adding, setAdding] = useState(false)

  if (playlist.isPending) {
    return (
      <>
        <BackButton fallback="/library" />
        <div className="flex flex-col items-center gap-4 pt-4">
          <Skeleton className="size-56 rounded-3xl" />
          <Skeleton className="h-7 w-48" />
        </div>
      </>
    )
  }
  if (playlist.isError) {
    return (
      <>
        <BackButton fallback="/library" />
        <Notice className="mt-6">{errorMessage(playlist.error)}</Notice>
      </>
    )
  }

  const p = playlist.data
  const missing = p.songs.filter((s) => !s.inLibrary)
  const shown = filter === 'missing' ? missing : filter === 'have' ? p.songs.filter((s) => s.inLibrary) : p.songs
  const cover = p.artwork ? artworkUrl(p.linkId, p.artwork, 600) : artworkUrl(p.songs[0]?.track.linkId ?? p.linkId, p.songs[0]?.track.artwork, 600)

  return (
    <>
      <BackButton fallback="/library" />
      <motion.header variants={stagger} initial="hidden" animate="show" className="flex flex-col items-center pt-2 pb-6 text-center">
        <motion.div initial={{ opacity: 0, scale: 0.92 }} animate={{ opacity: 1, scale: 1 }} transition={{ duration: 0.6, ease: easeOutExpo }}>
          <Artwork src={cover} className="size-56 rounded-3xl sm:size-64" />
        </motion.div>
        <motion.h1 variants={fadeUp} className="mt-6 text-title">
          {p.name}
        </motion.h1>
        <motion.p variants={fadeUp} className="mt-1 flex items-center gap-1.5 text-caption text-muted-foreground">
          <ProviderIcon icon={p.provider} className="size-4 rounded-[0.3rem] [&_svg]:size-2.5" />
          {[`by ${p.owner}`, `${p.songs.length} song${p.songs.length === 1 ? '' : 's'}`, haveLine(p, missing.length)].filter(Boolean).join(' · ')}
        </motion.p>
        {p.description && (
          <motion.p variants={fadeUp} className="mt-2 max-w-md text-sm text-muted-foreground">
            {p.description}
          </motion.p>
        )}
        <motion.div variants={fadeUp} className="mt-5 flex flex-wrap justify-center gap-2">
          <Button size="lg" disabled={!p.canEdit} onClick={() => setAdding(true)}>
            <Plus data-icon="inline-start" />
            Add a song
          </Button>
          <Button size="lg" variant="outline" onClick={() => void playlist.refetch()} disabled={playlist.isFetching} aria-label="Refresh">
            <RefreshCw className={cn(playlist.isFetching && 'animate-spin')} />
          </Button>
          <Button size="lg" variant="outline" asChild>
            <a href={p.url} target="_blank" rel="noreferrer" aria-label="Open in Spotify">
              <ExternalLink />
            </a>
          </Button>
        </motion.div>
      </motion.header>

      <Notice tone="info" className="mb-4">
        {!p.canEdit &&
          `Your Spotify account (${p.account}) can't add to this playlist yet. Ask ${p.owner} for the playlist's invite link, and open it while signed into that account.`}
      </Notice>
      <Notice tone="info" className="mb-4">
        {p.library.links === 0 ? (
          p.library.building ? (
            'Looking through your library… songs you have show as missing until it’s done.'
          ) : (
            <>
              Link your Navidrome in <Link to="/settings/services" className="underline">Settings › Services</Link> to see which of these
              you have.
            </>
          )
        ) : undefined}
      </Notice>
      {p.truncated && <Notice tone="info" className="mb-4">{`Only the first ${p.songs.length} songs are shown.`}</Notice>}

      {p.songs.length > 0 && (
        <ToggleGroup type="single" value={filter} onValueChange={(v) => v && setFilter(v as Filter)} aria-label="Show" className="mb-4">
          <ToggleGroupItem value="all">All</ToggleGroupItem>
          <ToggleGroupItem value="missing">Missing · {missing.length}</ToggleGroupItem>
          <ToggleGroupItem value="have">In library · {p.songs.length - missing.length}</ToggleGroupItem>
        </ToggleGroup>
      )}

      {shown.length === 0 ? (
        <p className="mt-6 text-center text-sm text-muted-foreground">
          {p.songs.length === 0 ? 'No songs yet. Add the first.' : filter === 'missing' ? 'You have every song. Nice.' : 'None of these are in your library yet.'}
        </p>
      ) : (
        <motion.ul variants={stagger} initial="hidden" animate="show" className="glass flex flex-col rounded-3xl px-3 py-2">
          {shown.map((s, i) => (
            <SongRow key={`${s.track.trackId}:${i}`} song={s} />
          ))}
        </motion.ul>
      )}

      <Unfollow playlist={p} />
      <AddToFollowedSheet playlist={p} open={adding} onOpenChange={setAdding} />
    </>
  )
}

function haveLine(p: FollowedPlaylist, missing: number) {
  if (p.library.links === 0 || p.songs.length === 0) return undefined
  return missing === 0 ? 'you have them all' : `${missing} missing`
}

function SongRow({ song: s }: { song: FollowedSong }) {
  const t = s.track
  const by = addedByName(s)
  return (
    <motion.li variants={fadeUp} className={cn('flex items-center gap-3 rounded-2xl py-1.5 pr-1', !s.inLibrary && 'opacity-80')}>
      <Artwork src={artworkUrl(t.linkId, t.artwork, 120)} className={cn('size-12 rounded-lg shadow-none', !s.inLibrary && 'grayscale')} />
      <div className="min-w-0 flex-1">
        <p className="truncate font-medium">{t.title}</p>
        <p className="truncate text-sm text-muted-foreground">
          {t.artists.map((a) => a.name).join(', ')}
          {by && ` · added by ${by}`}
          {s.addedAt && ` ${ago(s.addedAt)}`}
        </p>
      </div>
      <span className="hidden shrink-0 text-sm text-muted-foreground tabular-nums sm:block">{formatDuration(t.durationMs)}</span>
      {s.inLibrary ? (
        <span className="flex shrink-0 items-center gap-1 text-xs font-medium text-success" title="In your library">
          <CircleCheck className="size-4" />
          <span className="hidden sm:inline">Have it</span>
        </span>
      ) : (
        <Link
          to="/search"
          search={{ q: `${t.title} ${t.artists[0]?.name ?? ''}`.trim() }}
          title="Missing from your library. Search for it"
          className="flex shrink-0 items-center gap-1 rounded-full bg-amber-500/15 px-2 py-1 text-xs font-medium text-amber-600 outline-none focus-visible:ring-3 focus-visible:ring-ring/50 dark:text-amber-300"
        >
          <Search className="size-3.5" />
          Missing
        </Link>
      )}
    </motion.li>
  )
}

function Unfollow({ playlist: p }: { playlist: FollowedPlaylist }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const unfollow = useMutation({
    mutationFn: () => unfollowPlaylist(p.id),
    onSuccess: () => {
      followedChanged(qc)
      toast({ message: `Stopped following ${p.name}` })
      void navigate({ to: '/library' })
    },
    onError: (e) => toast({ message: errorMessage(e), tone: 'error' }),
  })
  return (
    <div className="mt-8 flex justify-center">
      <ConfirmButton
        onConfirm={() => unfollow.mutate()}
        pending={unfollow.isPending}
        label="Stop following"
        confirmLabel="Stop following? It stays on Spotify"
        icon={<Unlink />}
      />
    </div>
  )
}
