import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { LoaderCircle } from 'lucide-react'
import { useEffect, useState } from 'react'
import { errorMessage } from '@/api/errors'
import { AddButton } from '@/components/add-button'
import { Artwork } from '@/components/artwork'
import { ProviderIcon } from '@/components/provider-icon'
import { Sheet } from '@/components/sheet'
import { Input } from '@/components/ui/input'
import type { LaneStatus } from '@/hooks/use-add-to-lane'
import { artworkUrl, searchQuery, trackKey, type TrackResult } from '@/lib/browse'
import { addFollowedSong, followedChanged, rank, type FollowedPlaylist } from '@/lib/followed'
import { tap } from '@/lib/haptics'
import { toast } from '@/lib/toast'

/**
 * Finds a song in your library (or on any service you can search) and adds
 * it to a followed Spotify playlist. Songs from elsewhere are matched to
 * Spotify by the server.
 */
export function AddToFollowedSheet({
  playlist: p,
  open,
  onOpenChange,
}: {
  playlist: FollowedPlaylist
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const qc = useQueryClient()
  const [text, setText] = useState('')
  const q = useDebounced(text.trim(), 300)
  const results = useQuery({ ...searchQuery(q), enabled: open && q !== '', placeholderData: keepPreviousData })
  const [done, setDone] = useState<Record<string, LaneStatus>>({})

  const add = useMutation({
    mutationFn: (t: TrackResult) => addFollowedSong(p.id, { linkId: t.linkId, trackId: t.trackId }),
    onMutate: (t) => {
      tap()
      setDone((d) => ({ ...d, [trackKey(t)]: 'adding' }))
    },
    onSuccess: (r, t) => {
      setDone((d) => ({ ...d, [trackKey(t)]: 'added' }))
      followedChanged(qc, p.id)
      const as = r.matched && r.track.title !== t.title ? ` as “${r.track.title}”` : ''
      toast({ message: `Added “${t.title}” to ${p.name}${as}` })
    },
    onError: (e, t) => {
      setDone((d) => ({ ...d, [trackKey(t)]: 'idle' }))
      toast({ message: errorMessage(e), tone: 'error' })
    },
  })

  const tracks = rank(results.data?.groups ?? [], p.provider)

  return (
    <Sheet open={open} onOpenChange={onOpenChange} title={`Add to ${p.name}`} description="Find it in your library. It’s added on Spotify for everyone.">
      <Input autoFocus value={text} onChange={(e) => setText(e.target.value)} placeholder="Song or artist" aria-label="Search for a song" />
      {q === '' ? null : results.isPending ? (
        <LoaderCircle className="mx-auto animate-spin text-muted-foreground" />
      ) : tracks.length === 0 ? (
        <p className="text-sm text-muted-foreground">Nothing found.</p>
      ) : (
        <ul className="-mx-2 flex flex-col">
          {tracks.map(({ track: t, provider }) => (
            <li key={trackKey(t)} className="flex items-center gap-3 rounded-2xl p-2">
              <Artwork src={artworkUrl(t.linkId, t.artwork, 120)} className="size-11 rounded-lg shadow-none" />
              <span className="min-w-0 flex-1">
                <span className="block truncate font-medium">{t.title}</span>
                <span className="flex items-center gap-1.5 truncate text-sm text-muted-foreground">
                  <ProviderIcon icon={provider} className="size-4 rounded-[0.3rem] [&_svg]:size-2.5" />
                  <span className="truncate">{t.artists.map((a) => a.name).join(', ')}</span>
                </span>
              </span>
              <AddButton status={done[trackKey(t)] ?? 'idle'} onAdd={() => add.mutate(t)} title={t.title} />
            </li>
          ))}
        </ul>
      )}
    </Sheet>
  )
}

function useDebounced<T>(value: T, ms: number) {
  const [v, setV] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setV(value), ms)
    return () => clearTimeout(id)
  }, [value, ms])
  return v
}
