export const glassControls = {
  glassBlur: { min: 0, max: 50, initial: 0 },
  glassOpacity: { min: 0, max: 100, initial: 90 },
};

export function readGlassValue(key, value) {
  const { min, max, initial } = glassControls[key];
  const number = value == null ? NaN : Number(value);
  return Number.isFinite(number) ? Math.round(Math.min(max, Math.max(min, number))) : initial;
}
