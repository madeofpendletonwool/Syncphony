import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { ChevronRight, Link2 } from 'lucide-react'
import { motion } from 'motion/react'
import { useState } from 'react'
import { errorMessage } from '@/api/errors'
import { ProviderIcon } from '@/components/provider-icon'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { followedChanged, followedListQuery, followPlaylist } from '@/lib/followed'
import { fadeUp, stagger } from '@/lib/motion'
import { toast } from '@/lib/toast'

/**
 * Playlists friends keep on Spotify, followed through your own Spotify
 * account: a link to paste, and the ones you follow.
 */
export function FollowedShelf() {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const lists = useQuery(followedListQuery)
  const [url, setUrl] = useState('')
  const follow = useMutation({
    mutationFn: () => followPlaylist(url.trim()),
    onSuccess: (f) => {
      followedChanged(qc)
      setUrl('')
      void navigate({ to: '/followed/$followedId', params: { followedId: f.id } })
    },
    onError: (e) => toast({ message: errorMessage(e), tone: 'error' }),
  })
  const all = lists.data ?? []

  return (
    <section>
      <h2 className="mb-1 px-1 text-headline">Followed on Spotify</h2>
      <p className="mb-3 px-1 text-caption text-muted-foreground">
        Friends’ Spotify playlists: see which songs you have, and add yours from your library.
      </p>
      {all.length > 0 && (
        <motion.ul variants={stagger} initial="hidden" animate="show" className="glass mb-3 flex flex-col rounded-3xl p-2">
          {all.map((f) => (
            <motion.li key={f.id} variants={fadeUp}>
              <Link
                to="/followed/$followedId"
                params={{ followedId: f.id }}
                className="flex items-center gap-3 rounded-2xl p-2 transition-colors outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <ProviderIcon icon={f.provider} className="size-10 rounded-xl [&_svg]:size-5" />
                <span className="min-w-0 flex-1 truncate font-medium">{f.name}</span>
                <ChevronRight className="size-4 text-muted-foreground" />
              </Link>
            </motion.li>
          ))}
        </motion.ul>
      )}
      <form
        className="glass flex gap-2 rounded-3xl p-3"
        onSubmit={(e) => {
          e.preventDefault()
          if (url.trim()) follow.mutate()
        }}
      >
        <Input
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          placeholder="Paste a Spotify playlist link"
          aria-label="Spotify playlist link"
          inputMode="url"
          maxLength={2000}
        />
        <Button type="submit" disabled={!url.trim() || follow.isPending}>
          <Link2 data-icon="inline-start" />
          Follow
        </Button>
      </form>
    </section>
  )
}
