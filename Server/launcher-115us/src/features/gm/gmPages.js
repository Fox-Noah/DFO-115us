import { defineAsyncComponent } from "vue";
import { Backpack, Box, Coins, History, Mail, PawPrint, ScrollText, Settings2, Shirt, Sword, UserRound } from "lucide-vue-next";

const collection = defineAsyncComponent(() => import("./pages/GmCollectionPage.vue"));
const grant = defineAsyncComponent(() => import("./pages/GmGrantPage.vue"));
export const gmPages = [
  { id: "character", label: "角色属性", icon: UserRound, component: defineAsyncComponent(() => import("./pages/GmCharacterPage.vue")) },
  { id: "bag", label: "背包装备", icon: Backpack, component: collection, props: { mode: "bag", title: "背包装备" } },
  { id: "equipment", label: "装备发放", icon: Sword, component: grant, props: { mode: "equipment", title: "装备搜索" } },
  { id: "items", label: "物品发放", icon: Box, component: grant, props: { mode: "item", title: "物品搜索" } },
  { id: "pets", label: "宠物发放", icon: PawPrint, component: grant, props: { mode: "pet", title: "宠物搜索" } },
  { id: "fashion", label: "时装搭配", icon: Shirt, component: defineAsyncComponent(() => import("./fashion/FashionWorkbench.vue")) },
  { id: "records", label: "操作记录", icon: History, component: defineAsyncComponent(() => import("./pages/GmRecordsPage.vue")) },
  { id: "materials", label: "晶体仓库", icon: Coins, component: collection, props: { mode: "materials", title: "晶体仓库" } },
  { id: "quests", label: "任务管理", icon: ScrollText, component: collection, props: { mode: "quests", title: "任务管理" } },
  { id: "mail", label: "角色邮箱", icon: Mail, component: defineAsyncComponent(() => import("./pages/GmMailPage.vue")) },
  { id: "settings", label: "GM 设置", icon: Settings2, component: defineAsyncComponent(() => import("./pages/GmEnvironmentPage.vue")) },
];
