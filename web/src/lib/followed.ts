import { queryOptions, type QueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import { unwrap } from '@/api/errors'
import type { components } from '@/api/schema.gen'
import type { SearchGroup } from '@/lib/browse'

// Playlists friends keep on Spotify, followed through one of your own
// Spotify links (ADR 0020): see which songs your library has, and add yours.

export type FollowedSummary = components['schemas']['FollowedPlaylistSummary']
export type FollowedPlaylist = components['schemas']['FollowedPlaylist']
export type FollowedSong = components['schemas']['FollowedSong']

export const followedListQuery = queryOptions({
  queryKey: ['followed'],
  queryFn: () => unwrap(api.GET('/followed-playlists')),
})

/** A followed playlist, read afresh from its service. */
export const followedQuery = (id: string) =>
  queryOptions({
    queryKey: ['followed', id],
    queryFn: () => unwrap(api.GET('/followed-playlists/{followedId}', { params: { path: { followedId: id } } })),
    staleTime: 30_000,
  })

export function followPlaylist(url: string) {
  return unwrap(api.POST('/followed-playlists', { body: { url } }))
}

export function unfollowPlaylist(id: string) {
  return unwrap(api.DELETE('/followed-playlists/{followedId}', { params: { path: { followedId: id } } }))
}

export function addFollowedSong(id: string, song: { linkId: string; trackId: string }) {
  return unwrap(api.POST('/followed-playlists/{followedId}/songs', { params: { path: { followedId: id } }, body: song }))
}

/** Refreshes the list, and the playlist if given. */
export function followedChanged(qc: QueryClient, id?: string) {
  void qc.invalidateQueries({ queryKey: followedListQuery.queryKey, exact: true })
  if (id) void qc.invalidateQueries({ queryKey: followedQuery(id).queryKey })
}

/** "dana", or "you" for songs your own account added from Syncphony. */
export function addedByName(s: FollowedSong) {
  if (s.mine) return 'you'
  return s.addedBy
}

/** How long ago, roughly: "3d ago", "2mo ago". */
export function ago(iso: string, now = Date.now()) {
  const s = Math.max(0, (now - new Date(iso).getTime()) / 1000)
  if (s < 3600) return `${Math.max(1, Math.round(s / 60))}m ago`
  if (s < 86400) return `${Math.round(s / 3600)}h ago`
  if (s < 86400 * 45) return `${Math.round(s / 86400)}d ago`
  if (s < 86400 * 365) return `${Math.round(s / (86400 * 30))}mo ago`
  return `${Math.round(s / (86400 * 365))}y ago`
}

/** Songs found, your library's first: the playlist's own service last. */
export function rank(groups: SearchGroup[], playlistProvider: string) {
  const ordered = [...groups].sort((a, b) => Number(a.provider === playlistProvider) - Number(b.provider === playlistProvider))
  return ordered.flatMap((g) => g.tracks.map((track) => ({ track, provider: g.provider })))
}
