export type NewsCategory = "全部" | "更新" | "活动" | "公告";

export interface NewsItem {
  id: number;
  category: Exclude<NewsCategory, "全部">;
  date: string;
  title: string;
  summary: string;
  body: string;
  featured?: boolean;
}

export const mockNews: NewsItem[] = [
  {
    id: 1,
    category: "更新",
    date: "2026.12.03",
    title: "冬日版本 · 新篇章开启",
    summary: "新的冒险章节已准备就绪，前往阿拉德开启冬日旅程。",
    body: "本次更新带来新的冒险内容与界面优化。进入游戏后即可体验本期更新。",
    featured: true,
  },
  {
    id: 2,
    category: "活动",
    date: "2026.12.01",
    title: "阿拉德冬日礼遇",
    summary: "登录游戏，领取本周的冒险补给。",
    body: "活动期间登录游戏即可领取冬日补给。奖励内容与领取状态以游戏内实际显示为准。",
  },
  {
    id: 3,
    category: "公告",
    date: "2026.11.28",
    title: "服务维护时间说明",
    summary: "服务维护与版本更新安排。",
    body: "如遇例行维护，游戏频道会在维护期间暂时关闭。请关注后续公告。",
  },
  {
    id: 4,
    category: "更新",
    date: "2026.11.21",
    title: "启动器体验优化",
    summary: "客户端检查流程与公告浏览体验调整。",
    body: "优化客户端状态展示、启动器设置入口与公告列表的浏览方式。",
  },
];
