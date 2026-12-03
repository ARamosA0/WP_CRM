// runes counts code points, as the API does for password length, not
// UTF-16 units: "ñandú" is 5, an emoji is 1.
export function runes(s: string): number {
  return [...s].length
}
