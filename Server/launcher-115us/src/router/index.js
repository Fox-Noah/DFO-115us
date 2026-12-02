import { createRouter, createWebHashHistory } from "vue-router";
import HomeView from "../features/home/pages/HomeView.vue";

export default createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: "/", name: "home", component: HomeView },
    { path: "/gm", name: "gm", component: () => import("../features/gm/GmView.vue") },
    { path: "/preferences", name: "preferences", component: { render: () => null } },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});
