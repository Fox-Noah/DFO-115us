export const glassControls = {
  glassBlur: { min: 0, max: 12, initial: 5 },
  glassOpacity: { min: 0, max: 80, initial: 28 },
};

export function readGlassValue(key, value) {
  const { min, max, initial } = glassControls[key];
  const number = value == null ? NaN : Number(value);
  return Number.isFinite(number) ? Math.round(Math.min(max, Math.max(min, number))) : initial;
}
