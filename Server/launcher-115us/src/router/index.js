import { createRouter, createWebHashHistory } from "vue-router";
import HomeView from "../features/home/pages/HomeView.vue";
import NewsView from "../features/news/pages/NewsView.vue";
import ClientView from "../features/client/pages/ClientView.vue";
import AppearanceView from "../features/appearance/pages/AppearanceView.vue";
import SettingsView from "../features/settings/pages/SettingsView.vue";

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: "/", name: "home", component: HomeView, meta: { title: "首页" } },
    { path: "/news", name: "news", component: NewsView, meta: { title: "公告" } },
    { path: "/client", name: "client", component: ClientView, meta: { title: "客户端" } },
    { path: "/appearance", name: "appearance", component: AppearanceView, meta: { title: "外观" } },
    { path: "/settings", name: "settings", component: SettingsView, meta: { title: "设置" } },
  ],
  scrollBehavior: () => ({ top: 0, behavior: "smooth" }),
});

export default router;
