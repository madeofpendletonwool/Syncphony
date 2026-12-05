import { describe, expect, it } from 'vitest'
import type { SearchGroup, TrackResult } from '@/lib/browse'
import { addedByName, ago, rank, type FollowedSong } from '@/lib/followed'

const track = (trackId: string, linkId: string): TrackResult => ({
  linkId,
  provider: '',
  trackId,
  title: trackId,
  artists: [],
  durationMs: 0,
  explicit: false,
})

const group = (provider: string, ...tracks: TrackResult[]): SearchGroup => ({
  linkId: provider,
  ownerId: 'me',
  provider,
  accountLabel: provider,
  tracks,
  albums: [],
  artists: [],
  playlists: [],
})

describe('rank', () => {
  it('puts your library before the playlist’s own service', () => {
    const got = rank([group('spotify', track('s1', 'sp')), group('navidrome', track('n1', 'nd'), track('n2', 'nd'))], 'spotify')
    expect(got.map((r) => r.track.trackId)).toEqual(['n1', 'n2', 's1'])
    expect(got[2].provider).toBe('spotify')
  })
})

describe('addedByName', () => {
  it('says you for your own adds', () => {
    const s: FollowedSong = { track: track('a', 'l'), inLibrary: false, mine: true, addedBy: 'bot' }
    expect(addedByName(s)).toBe('you')
    expect(addedByName({ ...s, mine: false })).toBe('bot')
  })
})

describe('ago', () => {
  const now = Date.parse('2026-12-05T12:00:00Z')
  it('rounds to the biggest unit', () => {
    expect(ago('2026-12-05T11:59:50Z', now)).toBe('1m ago')
    expect(ago('2026-12-05T09:00:00Z', now)).toBe('3h ago')
    expect(ago('2026-12-01T12:00:00Z', now)).toBe('4d ago')
    expect(ago('2026-08-05T12:00:00Z', now)).toBe('4mo ago')
    expect(ago('2024-12-05T12:00:00Z', now)).toBe('2y ago')
  })
})
