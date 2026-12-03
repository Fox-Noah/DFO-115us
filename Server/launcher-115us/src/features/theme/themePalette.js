export const themeColors = {
  violet: { label: "幽紫", color: "#c6adff" },
  amber: { label: "琥珀", color: "#ffc576" },
  ice: { label: "冰蓝", color: "#98d8ff" },
  custom: { label: "自定义" },
};

export function readTheme(value) {
  return Object.hasOwn(themeColors, value) ? value : "violet";
}

export function readCustomColor(value) {
  return readColorOverride(value) ?? themeColors.violet.color;
}

export function readColorOverride(value) {
  return /^#[0-9a-f]{6}$/i.test(value) ? value : null;
}

export function themeTextColor(color) {
  const channels = color.slice(1).match(/../g);
  const neutral = [152, 150, 158];
  const channelReduction = [0, 8, 8];
  return "#" + channels.map((channel, index) => {
    const light = Math.round(parseInt(channel, 16) * 0.62 + 255 * 0.38);
    const value = Math.round(light * 0.76 + neutral[index] * 0.24);
    return Math.max(0, value - channelReduction[index]).toString(16).padStart(2, "0");
  }).join("");
}
