// The first server result is the verified GitHub Latest release.
export function visibleVersions(versions: string[], current?: string) {
  const rows = Array.from(new Set(versions)).slice(0, 10)
  if (current && !rows.includes(current)) return [...rows.slice(0, 9), current]
  return rows
}
