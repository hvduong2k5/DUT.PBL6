// Bookmarks from the older collections still open the corresponding shelf.
const legacyCategories = new Map([
  ["me-xung-keo-hue", "me-xung"],
  ["tra-cung-dinh", "tra-hue"],
  ["banh-cung-dinh", "banh-hue"],
  ["mut-hat-sen", "mut-hue"],
  ["keo-hat-sen", "mut-hue"],
  ["qua-bieu", "hop-qua"]
]);

export function canonicalCategory(slug: string): string {
  return legacyCategories.get(slug) ?? slug;
}
