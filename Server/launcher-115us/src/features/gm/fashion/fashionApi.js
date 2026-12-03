export function withPiece(outfit, piece) {
  if (outfit.some((item) => item.id === piece.id)) return outfit.filter((item) => item.id !== piece.id);
  return [...outfit.filter((item) => item.part !== piece.part), piece];
}
