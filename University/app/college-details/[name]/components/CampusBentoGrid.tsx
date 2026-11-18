'use client';

import { useState } from 'react';

export interface CampusHostelEntry {
  name: string;
  type?: string;
  facilities?: string[];
}

export interface CampusBentoGridProps {
  campusArea?: string;
  libraries?: string[];
  labs?: string[];
  sportsFacilities?: string[];
  hostels?: CampusHostelEntry[];
  diningOptions?: string[];
  transportDetails?: string[];
}

interface BentoTile {
  id: string;
  title: string;
  accent: string;
  wide: boolean;
  area?: string;
  items: string[];
}

const MAX_ITEMS = 6;
const PREVIEW_ITEMS = 2;

const TILE_ACCENTS = ['#9a3197', '#070642', '#0ea5e9', '#10b981', '#f59e0b'];

function collapseWhitespace(value: string): string {
  return value.trim().replace(/\s+/g, ' ');
}

function normalizeForMatch(value: string): string {
  return collapseWhitespace(value.toLowerCase().replace(/[^a-z0-9]+/g, ' '));
}

function fingerprint(value: string): string {
  return normalizeForMatch(value).slice(0, 80);
}

const STOPWORDS = new Set([
  'the', 'and', 'for', 'with', 'has', 'have', 'had', 'been', 'are', 'was', 'were',
  'its', 'this', 'that', 'these', 'those', 'from', 'into', 'over', 'under', 'also',
  'which', 'where', 'while', 'their', 'there', 'than', 'then', 'them', 'they',
  'all', 'any', 'can', 'may', 'not', 'but', 'our', 'you', 'out', 'per', 'via',
  'near', 'other', 'more', 'most', 'such', 'some', 'very', 'well', 'will', 'who',
  'his', 'her', 'one', 'two', 'use', 'used', 'using', 'new', 'etc',
]);

function wordTokens(value: string): Set<string> {
  return new Set(
    normalizeForMatch(value)
      .split(' ')
      .filter((token) => token.length >= 3 && !/^\d+$/.test(token) && !STOPWORDS.has(token)),
  );
}

function measureTokens(value: string): Set<string> {
  return new Set(
    normalizeForMatch(value)
      .split(' ')
      .filter((token) => /^\d{3,}$/.test(token)),
  );
}

/**
 * Same facility described twice in different words: "Central Digital Library (930
 * sq. m area, 19,190+ printed books…)" vs "The college library has been built in an
 * area of 930 sq. m…". Their fingerprints diverge within the first 80 characters,
 * so prose entries that repeat the same two measurements plus shared vocabulary are
 * treated as one description. Anchoring on measurements keeps similarly worded but
 * genuinely different facilities (two labs, two hostels) apart.
 */
function isSameSubjectProse(a: string, b: string): boolean {
  if (a.length < 40 || b.length < 40) return false;

  const measuresA = measureTokens(a);
  const measuresB = measureTokens(b);
  let sharedMeasures = 0;
  for (const measure of measuresA) {
    if (measuresB.has(measure)) sharedMeasures += 1;
  }
  if (sharedMeasures < 2) return false;

  const wordsA = wordTokens(a);
  const wordsB = wordTokens(b);
  let sharedWords = 0;
  for (const word of wordsA) {
    if (wordsB.has(word)) sharedWords += 1;
  }
  return sharedWords >= 2;
}

/**
 * Drops duplicate and near-duplicate entries: identical 80-char fingerprints,
 * entries whose normalized text is a substring of a longer kept entry, and prose
 * entries describing the same subject (see isSameSubjectProse). Longest variant
 * wins; surviving entries keep their original source order.
 */
function dedupeEntries(entries: readonly string[] | undefined): string[] {
  const cleaned = (entries ?? [])
    .filter((entry): entry is string => typeof entry === 'string')
    .map(collapseWhitespace)
    .filter((entry) => normalizeForMatch(entry).length > 0);

  const candidates = cleaned
    .map((text, index) => ({ text, index, norm: normalizeForMatch(text) }))
    .sort((a, b) => b.text.length - a.text.length || a.index - b.index);

  const keptNorms: string[] = [];
  const keptFingerprints = new Set<string>();
  const kept: Array<{ text: string; index: number }> = [];

  for (const candidate of candidates) {
    const print = fingerprint(candidate.text);
    if (keptFingerprints.has(print)) continue;
    if (keptNorms.some((norm) => norm.includes(candidate.norm))) continue;
    if (kept.some((entry) => isSameSubjectProse(entry.text, candidate.text))) continue;
    keptFingerprints.add(print);
    keptNorms.push(candidate.norm);
    kept.push({ text: candidate.text, index: candidate.index });
  }

  return kept.sort((a, b) => a.index - b.index).map((entry) => entry.text);
}

function hostelToLine(hostel: CampusHostelEntry | undefined): string {
  if (!hostel || typeof hostel.name !== 'string') return '';
  const name = collapseWhitespace(hostel.name);
  if (!name) return '';
  const type = typeof hostel.type === 'string' ? collapseWhitespace(hostel.type) : '';
  const facilities = (hostel.facilities ?? [])
    .filter((facility): facility is string => typeof facility === 'string')
    .map(collapseWhitespace)
    .filter(Boolean)
    .slice(0, 3);
  const heading =
    type && !name.toLowerCase().includes(type.toLowerCase()) ? `${name} — ${type}` : name;
  return facilities.length ? `${heading} · ${facilities.join(', ')}` : heading;
}

function buildTiles(props: CampusBentoGridProps): BentoTile[] {
  const area = typeof props.campusArea === 'string' ? collapseWhitespace(props.campusArea) : '';

  const campusItems = [
    ...dedupeEntries(props.sportsFacilities).map((item) => `Sports: ${item}`),
    ...dedupeEntries(props.diningOptions).map((item) => `Dining: ${item}`),
  ];
  const libraryItems = dedupeEntries(props.libraries);
  const labItems = dedupeEntries(props.labs);
  const hostelItems = dedupeEntries(
    (props.hostels ?? []).filter(Boolean).map((hostel) => hostelToLine(hostel)),
  );
  const transportItems = dedupeEntries(props.transportDetails);

  const tiles: BentoTile[] = [
    {
      id: 'campus',
      title: 'Campus & Infrastructure',
      accent: TILE_ACCENTS[0],
      wide: true,
      area: area || undefined,
      items: campusItems,
    },
    {
      id: 'library',
      title: 'Library & Knowledge Centre',
      accent: TILE_ACCENTS[1],
      wide: false,
      items: libraryItems,
    },
    {
      id: 'labs',
      title: 'Labs & Research Centres',
      accent: TILE_ACCENTS[2],
      wide: false,
      items: labItems,
    },
    {
      id: 'hostel',
      title: 'Hostel & Residential Life',
      accent: TILE_ACCENTS[3],
      wide: false,
      items: hostelItems,
    },
    {
      id: 'transport',
      title: 'Transportation Fleet',
      accent: TILE_ACCENTS[4],
      wide: false,
      items: transportItems,
    },
  ];

  return tiles.filter((tile) => tile.items.length > 0 || Boolean(tile.area));
}

export default function CampusBentoGrid(props: CampusBentoGridProps) {
  const tiles = buildTiles(props);
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  if (tiles.length === 0) return null;

  return (
    <div
      style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))',
        gap: '16px',
        margin: '24px 0',
      }}
    >
      {tiles.map((tile) => {
        const total = tile.items.length;
        const isExpanded = Boolean(expanded[tile.id]);
        const shown = Math.min(total, isExpanded ? MAX_ITEMS : PREVIEW_ITEMS);
        const remaining = total - shown;
        const count = total + (tile.area ? 1 : 0);

        return (
          <div
            key={tile.id}
            className={tile.wide ? 'campus-bento-wide' : undefined}
            style={{
              background: '#ffffff',
              border: '1px solid #e2e8f0',
              borderLeft: `3px solid ${tile.accent}`,
              borderRadius: '14px',
              padding: '18px 20px',
              boxShadow: '0 2px 10px rgba(7, 6, 66, 0.05)',
              display: 'flex',
              flexDirection: 'column',
              minWidth: 0,
            }}
          >
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: '10px',
                marginBottom: '10px',
              }}
            >
              <h3
                style={{
                  fontSize: '15px',
                  fontWeight: 700,
                  color: '#070642',
                  margin: 0,
                  lineHeight: 1.3,
                }}
              >
                {tile.title}
              </h3>
              <span
                style={{
                  flex: '0 0 auto',
                  fontSize: '11px',
                  fontWeight: 700,
                  color: tile.accent,
                  background: '#f8fafc',
                  border: `1px solid ${tile.accent}33`,
                  borderRadius: '9999px',
                  padding: '2px 8px',
                  lineHeight: 1.4,
                }}
              >
                {count}
              </span>
            </div>

            {tile.area && (
              <div
                style={{
                  fontSize: '12px',
                  fontWeight: 600,
                  color: tile.accent,
                  background: '#f8fafc',
                  border: '1px solid #e2e8f0',
                  borderRadius: '8px',
                  padding: '6px 10px',
                  marginBottom: tile.items.length ? '10px' : 0,
                  overflowWrap: 'anywhere',
                }}
              >
                {tile.area}
              </div>
            )}

            {total > 0 && (
              <ul
                style={{
                  listStyle: 'none',
                  margin: 0,
                  padding: 0,
                  display: 'flex',
                  flexDirection: 'column',
                  gap: '8px',
                }}
              >
                {tile.items.slice(0, shown).map((item) => (
                  <li
                    key={item}
                    style={{
                      display: 'flex',
                      alignItems: 'flex-start',
                      gap: '8px',
                      fontSize: '13px',
                      lineHeight: 1.55,
                      color: '#475569',
                    }}
                  >
                    <span
                      aria-hidden="true"
                      style={{
                        flex: '0 0 auto',
                        width: '5px',
                        height: '5px',
                        marginTop: '7px',
                        borderRadius: '50%',
                        background: tile.accent,
                      }}
                    />
                    <span style={{ minWidth: 0, overflowWrap: 'anywhere' }}>{item}</span>
                  </li>
                ))}
              </ul>
            )}

            {remaining > 0 && (
              <div
                style={{
                  fontSize: '11px',
                  fontWeight: 600,
                  color: '#475569',
                  marginTop: '8px',
                }}
              >
                +{remaining} more
              </div>
            )}

            {total > PREVIEW_ITEMS && (
              <button
                type="button"
                onClick={() =>
                  setExpanded((prev) => ({ ...prev, [tile.id]: !prev[tile.id] }))
                }
                style={{
                  marginTop: '10px',
                  alignSelf: 'flex-start',
                  background: 'transparent',
                  border: 'none',
                  padding: 0,
                  cursor: 'pointer',
                  fontSize: '12px',
                  fontWeight: 700,
                  color: tile.accent,
                }}
              >
                {isExpanded ? 'Show less' : 'Show all'}
              </button>
            )}
          </div>
        );
      })}
    </div>
  );
}
