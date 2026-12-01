# 枪手/魔法师主动BUFF覆盖矩阵

注册表逐条覆盖，名称/类型采用原始tag遍历，避免meta忽略最外dungeon的漏项。

|职业|ID|名称|路径|状态|裁定|
|---|---:|---|---|---|---|
|gunner|1|爆裂弹|skill/gunner/bulletexplosive.skl|retained_or_excluded|超负荷装填下三选一的互斥基本射击形态，标有normal attack skill；不是独立肉食式数值BUFF|
|gunner|2|特性弹|skill/gunner/bulletspecific.skl|retained_or_excluded|超负荷装填下三选一的属性异常弹种选择，保留基本射击的异常特色|
|gunner|3|回旋踢|skill/gunner/windmill.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|4|膝撞|skill/gunner/aerialknee.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|5|溃灭射击|skill/gunner/headshot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|6|踏射|skill/gunner/punisher.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|7|瞬踢|skill/gunner/fastknee.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|8|起身回旋踢|skill/gunner/risingwindmill.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|9|乱射|skill/gunner/randomshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|10|远程格挡|skill/gunner/bulletguard.skl|retained_or_excluded|防御动作及短触发速度，不是近常驻BUFF|
|gunner|11|快速拔枪|skill/gunner/fastshoot.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|12|M-137格林机枪|skill/gunner/gatling.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|13|M-3喷火器|skill/gunner/flamethrower.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|14|炙烤|skill/gunner/aerialgatling.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|15|移动射击|skill/gunner/walkshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|18|左轮奥义|skill/gunner/poweruprevolver.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|20|溃灭回射|skill/gunner/turningshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|21|重火器精通|skill/gunner/subweaponmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|26|心灵反击|skill/gunner/countershoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|27|RX-78追击者|skill/gunner/robotrx78.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|28|EZ-8爆破者|skill/gunner/robotez8.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|29|EX-S毒蛇炮|skill/gunner/robotexs.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|30|银弹|skill/gunner/silverbullet.skl|retained_or_excluded|计数弹药，按射击次数耗尽，无持续时间字段，不是可一直保留的肉食式数值增益|
|gunner|33|空中射击|skill/gunner/stayonjumpshoot.skl|modified|空中射击集中输出窗口，12秒/40秒；女弹药引用冷却和持续加成同步收束|
|gunner|34|重火器拔击|skill/gunner/hitonsubweapon.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|35|浮空劫击|skill/gunner/airraid.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|36|聚焦喷火器|skill/gunner/flamethrowerboost.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|37|浮空铲|skill/gunner/highanglesliding.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|38|FM-31榴弹发射器|skill/gunner/fm31.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|39|激光炮|skill/gunner/laserrifle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|40|反坦克炮|skill/gunner/steyrheavyrifle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|41|蓄电激光炮|skill/gunner/laserriflecharge.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|42|嗜战追击者|skill/gunner/rx78ofcrisis.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|43|伪装|skill/gunner/camouflage.skl|modified|团队隐蔽与回避防守窗口，18秒/60秒，防御和回避强度保留|
|gunner|44|重火器奥义|skill/gunner/subweaponpowerup/subweaponpowerup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|45|量子爆弹|skill/gunner/uraniumbomb.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|46|机械改良|skill/gunner/robotics.skl|modified|机器人与本体协同爆发，12秒/40秒|
|gunner|47|浮空弹|skill/gunner/liftshot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|48|交叉射击|skill/gunner/crossshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|50|机械引爆|skill/gunner/robotsexplosion.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|51|双鹰回旋|skill/gunner/doublegunhawk.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|52|贯穿弹|skill/gunner/bulletpenetrate.skl|retained_or_excluded|超负荷装填下三选一的互斥基本射击形态，保留穿透/射程职业机制|
|gunner|53|凝固汽油弹|skill/gunner/napalmbomb.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|54|卫星射线|skill/gunner/satellitelaser.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|55|漫游枪手皮甲专精|skill/gunner/armormasteryleatherrg.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|56|G-14手雷|skill/gunner/grenadenone.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|57|G-35L感电手雷|skill/gunner/grenadelight.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|58|G-18C冰冻手雷|skill/gunner/grenadewater.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|59|空投支援|skill/gunner/mechadrop.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|60|死亡左轮|skill/gunner/revolvercriticaldamageup.skl|modified|高暴击收益短爆发，10秒/50秒|
|gunner|61|弹药专家皮甲专精|skill/gunner/armormasteryleathersp.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|62|潜能爆发|skill/gunner/subweaponstuckdown.skl|modified|重火器集中火力，12秒/40秒|
|gunner|63|空战机械 : 风暴|skill/gunner/robottempester.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|64|疯狂射击|skill/gunner/desperado.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|65|卫星定位|skill/gunner/radarstuckdown.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|66|死亡印记|skill/gunner/markofdeath.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|67|盖波加之拳|skill/gunner/gaebolgpunch.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|68|斗志之歌|skill/gunner/lastfightingspirit.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|69|弹药主宰|skill/gunner/advancedbullet.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|70|黑玫瑰特种战队|skill/gunner/blackrose.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|71|X-1压缩量子炮|skill/gunner/extruder.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|72|多重射击|skill/gunner/multiheadshot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|73|加农炮|skill/gunner/cannonball.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|74|强制 - 加农炮|skill/gunner/cancelcannonball.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|75|FM-92刺弹炮|skill/gunner/stinger.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|76|闪击地雷|skill/gunner/flashmine.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|77|C4飞弹|skill/gunner/c4.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|78|尼尔狙击|skill/gunner/nielsniping.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|79|G-1科罗纳|skill/gunner/g1.skl|retained_or_excluded|G系列核心召唤/形态攻击体系|
|gunner|80|改装 : G-2旋雷者|skill/gunner/g2.skl|retained_or_excluded|G系列核心改装形态|
|gunner|81|改装 : G-3捕食者|skill/gunner/g3.skl|retained_or_excluded|G系列核心改装形态|
|gunner|83|拦截机工厂|skill/gunner/sparrowfactory.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|91|机械师布甲专精|skill/gunner/armormasteryclothmn.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|92|枪炮师重甲专精|skill/gunner/armormasteryheavyru.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|101|回旋劫击|skill/gunner/airraidex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|102|轻火力速射|skill/gunner/pistolcarbine.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|103|G-61重力手雷|skill/gunner/gravitygrenade.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|104|压制射击|skill/gunner/suppressingfire.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|105|EZ-10反击者|skill/gunner/robotez8ex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|106|EX-S零式毒蛇炮|skill/gunner/robotexsex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|107|等离子放射器|skill/gunner/plasmaboost.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|108|FM-92特殊刺弹炮|skill/gunner/stingerex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|109|聚合弹|skill/gunner/chargebuster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|111|花式枪术|skill/gunner/stylish.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|112|弹药改良|skill/gunner/bulletmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|113|手雷精通|skill/gunner/straybulletmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|115|重火力支援|skill/gunner/dangerclose.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|116|超新星核爆|skill/gunner/supernova.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|117|战地功勋|skill/gunner/warhero.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|118|G-38智能手雷|skill/gunner/g38arg.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|119|HS-1机械助手|skill/gunner/hs1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|120|TX-45特攻队|skill/gunner/ateam.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|121|TN-80终结者|skill/gunner/dimensionrunner.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|122|超时空行军|skill/gunner/hellmarch.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|123|地脉震荡器|skill/gunner/seismicwave.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|125|毁灭射线|skill/gunner/bursterbeamnew.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|126|重火器改良|skill/gunner/heavyweaponalteration.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|127|疾风骤雨|skill/gunner/fastdraw.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|129|射击掌握|skill/gunner/headshotmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|130|第七翼动|skill/gunner/seventhflow/seventhflow.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|169|后跳|skill/gunner/backstep.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|170|强化 - 后跳|skill/common/escapebackstep.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|172|轻甲精通|skill/gunner/armormasterylight.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|173|重甲精通|skill/gunner/armormasteryheavy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|174|基础精通|skill/gunner/basicattackup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|175|跃翔|skill/gunner/jumppowerup.skl|modified|跳跃机动增益保持10秒，冷却20秒，覆盖50%|
|gunner|179|物品分解|skill/gunner/disjointitem.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|181|精工|skill/gunner/compoundcraft.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|182|纺织|skill/gunner/compoundweaving.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|183|机械|skill/gunner/compoundmachine.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|184|炼金|skill/gunner/compoundchemistry.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|185|皮甲精通|skill/gunner/armormasteryleather.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|186|暴击|skill/gunner/physicalcriticalhitup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|187|布甲精通|skill/gunner/armormasterycloth.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|190|受身蹲伏|skill/gunner/quickstanding.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|195|生命之源|skill/gunner/basichpmaxup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|196|板甲精通|skill/gunner/armormasteryplate.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|197|攻击类型转换|skill/gunner/conversion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|200|公会 : 增加角色属性|skill/gunner/statusup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|201|极速成长|skill/gunner/experienceup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|191|附魔|skill/gunner/enchant.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|192|制作召唤人偶|skill/gunner/dollmaking.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|193|炼金术|skill/gunner/alchemy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|194|开启分解商店|skill/gunner/opendisjointshop.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|233|强化 - 三连发|skill/gunner/tripletapex.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|255|子弹爆破|skill/gunner/bulletbuster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|256|火焰电压|skill/gunner/firevolt.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|257|三连发|skill/gunner/tripletap.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|258|死亡突袭|skill/gunner/deadlyapproach.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|259|弹夹改装|skill/gunner/magazinedrum.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|260|兵器研究|skill/gunner/weaponexpert.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|261|超负荷装填|skill/gunner/overcharge.skl|native_integrated_user_pending|已部署原生state+678读取新增level3，地下城12000ms，PVP0保持原无限；原三列保留；静态与两模式机码夹具通过，待用户实机；超负荷装填12秒/40秒(30%)；新增原生绑定level3，PVE12000ms/PVP0，原三列保留；持续由主控模式感知原生补丁消费|
|gunner|262|机械指令|skill/gunner/holdandgo.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|263|光反应能量模块|skill/gunner/solarmodulesystem.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|264|RX-60陷阱追击者|skill/gunner/robotrx60.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|265|方舟反应堆|skill/gunner/arkreactor.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|267|M18阔剑地雷|skill/gunner/m18claymore.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|268|镭射狙击|skill/gunner/lockonsupport.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|270|光热反应|skill/gunner/dualtrigger.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|272|抹杀|skill/gunner/wipeout.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|275|中子爆弹|skill/gunner/msc7.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|290|HS-1全息机械猎手|skill/gunner/virtualrush.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|291|GW-16瓦尔德斯坦|skill/gunner/gw16.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|292|索菲亚|skill/gunner/sophia.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|318|卓越之力|skill/gunner/instantrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|319|卓越之力|skill/gunner/instantrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|320|卓越之力|skill/gunner/instantrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|321|卓越之力|skill/gunner/instantrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|322|觉醒之抉择|skill/gunner/clueofawakening1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|323|觉醒之抉择|skill/gunner/clueofawakening2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|324|觉醒之抉择|skill/gunner/clueofawakening3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|325|觉醒之抉择|skill/gunner/clueofawakening4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|326|超卓之心|skill/gunner/temporaryrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|327|超卓之心|skill/gunner/temporaryrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|328|超卓之心|skill/gunner/temporaryrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|329|超卓之心|skill/gunner/temporaryrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|330|超动力补给包|skill/gunner/overpack.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|331|机械概论|skill/gunner/robotengineering.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|333|连锁卫星|skill/gunner/interlocksatellite.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|334|ML-95火炮发射器|skill/gunner/mldrs95.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|335|裂核轨道炮|skill/gunner/orbitaldisaster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|336|卓尔不群|skill/gunner/outstanding.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|337|爆燃突击|skill/gunner/accelationtrigger.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|338|鹰眸·致命危机|skill/gunner/deathcrisis.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|339|赤诚之心|skill/gunner/allegiant.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|340|皇鹰特战队|skill/gunner/eternalbuster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|341|赤魂·风暴狙击|skill/gunner/wildrnessstorm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|342|烟尘弹|skill/gunner/dustshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|356|合金改装|skill/gunner/alteration.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|357|合金战士轻甲精通|skill/gunner/armormasterylight_assault.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|358|超频 : 压制|skill/gunner/suppress.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|359|合金战士自动手枪精通|skill/gunner/automaticpistolmastery_assault.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|360|瞄准射击|skill/gunner/aimshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|361|弱点扫描|skill/gunner/sensibility.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|362|改装榴弹|skill/gunner/burstbomb.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|363|枪托强击|skill/gunner/bashstock.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|364|超频 : 重盾保卫|skill/gunner/bodybunker.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|365|心脏驱动|skill/gunner/activation.skl|modified|攻速移动及增伤复合窗口，12秒/40秒；static0由持续时间tooltip映射确认|
|gunner|366|改造烟尘弹|skill/gunner/alterationdustshoot.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|367|三连霰弹|skill/gunner/triplegunshot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|368|磁力手雷|skill/gunner/neodymiumfusee.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|369|超频 : 机械冲撞|skill/gunner/breachingdown.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|370|爆裂飞踢|skill/gunner/mcpice.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|371|战略轰炸|skill/gunner/scorchtactics.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|372|雷达扫射|skill/gunner/directfeedback.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|373|机体复原|skill/gunner/retrofit.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|374|超频 : 全领域攻击|skill/gunner/deathfield.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|375|超频 : 电流闪踢|skill/gunner/dynamitekick.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|376|堡垒轰击|skill/gunner/fortressblitz.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|377|躯体重塑|skill/gunner/reconstructionbody.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|378|AT-SO步行者|skill/gunner/at-sowalker.skl|retained_or_excluded|核心搭乘/火力载体，不是纯数值BUFF|
|gunner|379|步行者中止指令|skill/gunner/walkerattackstop.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|380|炎神攻城炮|skill/gunner/raytheoncirt.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|381|超频 : 伊奎利斯-MR|skill/gunner/equalismr.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|382|诺维尔计划 : 涅槃|skill/gunner/projectnovelparts.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|383|超频 : 音速瞬杀|skill/gunner/soniccollide.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|384|超频 : 末世终结之战|skill/gunner/finaldesperation.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|385|卓越之力|skill/gunner/instantrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|386|觉醒之抉择|skill/gunner/clueofawakening5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|387|超卓之心|skill/gunner/temporaryrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|400|电弧能量释放|skill/gunner/arcdischarge.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|402|狙击手增援|skill/gunner/returnedsniper.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|403|电磁弹 : 麦克斯韦|skill/gunner/maxwell.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|451|ComboMastery|skill/common/combomastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|452|技能连招|skill/common/skillpresettype1.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|481|BasicAttackGrowType0|skill/gunner/basicattackgrowtype0.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|482|BasicAttackGrowType1|skill/gunner/basicattackgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|483|BasicAttackGrowType2|skill/gunner/basicattackgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|484|BasicAttackGrowType3|skill/gunner/basicattackgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|485|BasicAttackGrowType4|skill/gunner/basicattackgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|486|BasicAttackGrowType5|skill/gunner/basicattackgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|491|EquipmentSkillGrowType1|skill/gunner/equipmentskillgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|492|EquipmentSkillGrowType2|skill/gunner/equipmentskillgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|493|EquipmentSkillGrowType3|skill/gunner/equipmentskillgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|494|EquipmentSkillGrowType3|skill/gunner/equipmentskillgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|495|EquipmentSkillGrowType5|skill/gunner/equipmentskillgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|501|唤醒|skill/gunner/latentability.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|502|唤醒|skill/gunner/latentability1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|503|唤醒|skill/gunner/latentability2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|504|后跳|skill/common/tagin.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|505|后跳|skill/common/tagout.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|gunner|506|觉醒之抉择|skill/gunner/clueofawakening.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|gunner|511|防具精通|skill/gunner/armormasteryetc.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|1|爆裂弹|skill/atgunner/bulletexplosive.skl|retained_or_excluded|超负荷装填下三选一的互斥基本射击形态，标有normal attack skill；不是独立肉食式数值BUFF|
|atgunner|2|特性弹|skill/atgunner/bulletspecific.skl|retained_or_excluded|超负荷装填下三选一的属性异常弹种选择，保留基本射击的异常特色|
|atgunner|3|上旋踢|skill/atgunner/windmill.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|4|后撩踢|skill/atgunner/aerialknee.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|5|溃灭射击|skill/atgunner/headshot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|6|钉刺射|skill/atgunner/punisher.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|7|刺踢|skill/atgunner/fastknee.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|8|起身上旋踢|skill/atgunner/risingwindmill.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|9|枪舞|skill/atgunner/randomshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|10|远程格挡|skill/atgunner/bulletguard.skl|retained_or_excluded|防御动作及短触发速度，不是近常驻BUFF|
|atgunner|11|快速拔枪|skill/atgunner/fastshoot.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|12|M-137格林机枪|skill/atgunner/gatling.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|13|M-3喷火器|skill/atgunner/flamethrower.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|14|炙烤|skill/atgunner/aerialgatling.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|15|移动射击|skill/atgunner/walkshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|16|单兵推进器|skill/atgunner/nitromotor.skl|passive_coverage_preserved|被动使空中射击持续无限及冷却5秒；按用户最新许可保留，主技能直接12秒/CD40秒仍保留为无被动基础|
|atgunner|17|便携式地雷|skill/atgunner/lightmine.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|18|左轮奥义|skill/atgunner/poweruprevolver.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|20|溃灭回射|skill/atgunner/turningshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|21|重火器精通|skill/atgunner/subweaponmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|26|心灵反击|skill/atgunner/countershoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|27|RX-78追击者|skill/atgunner/robotrx78.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|28|EZ-8爆破者|skill/atgunner/robotez8.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|29|EX-S毒蛇炮|skill/atgunner/robotexs.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|30|银弹|skill/atgunner/silverbullet.skl|retained_or_excluded|计数弹药，按射击次数耗尽，无持续时间字段，不是可一直保留的肉食式数值增益|
|atgunner|31|弹药改良|skill/atgunner/bulletreinforce.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|33|空中射击|skill/atgunner/stayonjumpshoot.skl|modified|空中射击集中输出窗口，12秒/40秒；女弹药引用冷却和持续加成同步收束|
|atgunner|34|重火器拔击|skill/atgunner/hitonsubweapon.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|35|音速劫击|skill/atgunner/airraid.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|36|聚焦喷火器|skill/atgunner/flamethrowerboost.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|37|浮空铲|skill/atgunner/highanglesliding.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|38|FM-31榴弹发射器|skill/atgunner/fm31.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|39|激光炮|skill/atgunner/laserrifle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|40|反坦克炮|skill/atgunner/steyrheavyrifle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|41|蓄电激光炮|skill/atgunner/laserriflecharge.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|42|危机追击者|skill/atgunner/rx78ofcrisis.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|43|伪装|skill/atgunner/camouflage.skl|modified|团队隐蔽与回避防守窗口，18秒/60秒，防御和回避强度保留|
|atgunner|44|重火器奥义|skill/atgunner/subweaponpowerup/subweaponpowerup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|45|量子爆弹|skill/atgunner/uraniumbomb.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|46|机械改良|skill/atgunner/robotics.skl|modified|机器人与本体协同爆发，12秒/40秒|
|atgunner|47|浮空弹|skill/atgunner/liftshot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|48|交叉射击|skill/atgunner/crossshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|49|弹匣扩充|skill/atgunner/increasebulletbuffcount.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|50|机械引爆|skill/atgunner/robotsexplosion.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|51|双鹰回旋|skill/atgunner/doublegunhawk.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|52|贯穿弹|skill/atgunner/bulletpenetrate.skl|retained_or_excluded|超负荷装填下三选一的互斥基本射击形态，保留穿透/射程职业机制|
|atgunner|53|凝固汽油弹|skill/atgunner/napalmbomb.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|55|漫游枪手皮甲专精|skill/atgunner/armormasteryleatherrg.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|56|G-14手雷|skill/atgunner/grenadenone.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|57|G-35L感电手雷|skill/atgunner/grenadelight.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|58|G-18C冰冻手雷|skill/atgunner/grenadewater.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|60|死亡左轮|skill/atgunner/revolvercriticaldamageup.skl|modified|高暴击收益短爆发，10秒/50秒|
|atgunner|61|弹药专家皮甲专精|skill/atgunner/armormasteryleathersp.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|62|潜能爆发|skill/atgunner/subweaponstuckdown.skl|modified|重火器集中火力，12秒/40秒|
|atgunner|63|空战机械 : 狂风|skill/atgunner/robottempester.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|71|X-1压缩量子炮|skill/atgunner/extruder.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|72|多重射击|skill/atgunner/multiheadshot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|73|加农炮|skill/atgunner/cannonball.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|75|FM-92榴弹|skill/atgunner/lancer.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|76|闪击地雷|skill/atgunner/flashmine.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|77|C4飞弹|skill/atgunner/c4.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|78|尼尔狙击|skill/atgunner/nielsniping.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|79|G-1科罗纳|skill/atgunner/g1.skl|retained_or_excluded|G系列核心召唤/形态攻击体系|
|atgunner|80|改装 : G-2旋雷者|skill/atgunner/g2.skl|retained_or_excluded|G系列核心改装形态|
|atgunner|81|改装 : G-3捕食者|skill/atgunner/g3.skl|retained_or_excluded|G系列核心改装形态|
|atgunner|83|拦截机工厂|skill/atgunner/sparrowfactory.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|91|机械师布甲专精|skill/atgunner/armormasteryclothmn.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|92|枪炮师重甲专精|skill/atgunner/armormasteryheavyru.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|93|超温重火器|skill/atgunner/overheat.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|94|隐匿切割|skill/atgunner/veiledcut.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|95|G系扩张|skill/atgunner/gextension.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|96|改装 : G-0战争领主|skill/atgunner/g0.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|97|远古粒子炮|skill/atgunner/ancienttrigger.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|98|EMP磁暴|skill/atgunner/empstorm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|99|弹药强化|skill/atgunner/weaponreinforce.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|100|双枪极舞刃|skill/atgunner/twingunblade.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|101|回闪劫击|skill/atgunner/airraidex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|102|轻火力速射|skill/atgunner/pistolcarbine.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|103|G-61重力手雷|skill/atgunner/gravitygrenade.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|104|压制射击|skill/atgunner/suppressingfire.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|107|等离子放射器|skill/atgunner/plasmaboost.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|108|FM-92特殊榴弹|skill/atgunner/lancersw.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|109|聚合弹|skill/atgunner/chargebuster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|111|花式枪术|skill/atgunner/stylish.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|113|手雷精通|skill/atgunner/straybulletmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|165|决战之日|skill/atgunner/dday.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|169|后跳|skill/atgunner/backstep.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|170|强化 - 后跳|skill/common/escapebackstep.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|172|轻甲精通|skill/atgunner/armormasterylight.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|173|重甲精通|skill/atgunner/armormasteryheavy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|174|基础精通|skill/atgunner/basicattackup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|175|跃翔|skill/atgunner/jumppowerup.skl|modified|跳跃机动增益保持10秒，冷却20秒，覆盖50%|
|atgunner|179|物品分解|skill/atgunner/disjointitem.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|181|精工|skill/atgunner/compoundcraft.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|182|纺织|skill/atgunner/compoundweaving.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|183|机械|skill/atgunner/compoundmachine.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|184|炼金|skill/atgunner/compoundchemistry.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|185|皮甲精通|skill/atgunner/armormasteryleather.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|186|暴击|skill/atgunner/physicalcriticalhitup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|187|布甲精通|skill/atgunner/armormasterycloth.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|190|受身蹲伏|skill/atgunner/quickstanding.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|191|附魔|skill/atgunner/enchant.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|192|制作召唤人偶|skill/atgunner/dollmaking.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|193|炼金术|skill/atgunner/alchemy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|194|开启分解商店|skill/atgunner/opendisjointshop.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|195|生命之源|skill/atgunner/basichpmaxup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|196|板甲精通|skill/atgunner/armormasteryplate.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|197|攻击类型转换|skill/atgunner/conversion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|200|公会 : 增加角色属性|skill/atgunner/statusup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|201|极速成长|skill/atgunner/experienceup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|233|绯红盛宴|skill/atgunner/bloodycarnival.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|234|锁链截击|skill/atgunner/chainsnatch.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|235|枪刃改良|skill/atgunner/sawblade.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|236|锁链切割|skill/atgunner/chaindevider.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|237|死亡锁链|skill/atgunner/killpoint.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|239|血舞祭|skill/atgunner/bloodnchain.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|242|重武装改造|skill/atgunner/alphasupport.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|244|PT-15原始型压缩炮|skill/atgunner/pt-15.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|245|火力全开|skill/atgunner/operationraze.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|246|G-X主宰者|skill/atgunner/goperator.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|247|电能转换|skill/atgunner/transformation.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|249|雷行者|skill/atgunner/g4.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|250|终结者 : 博尔特MX|skill/atgunner/mecabolt.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|251|制空掌握|skill/atgunner/keyofproof.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|252|无限补给|skill/atgunner/quartermaster.skl|modified|无限补给高密度榴弹窗口8秒/32秒，各等级持续统一，增益成长保留|
|atgunner|253|G-96热压手雷|skill/atgunner/g96thermobaricgranade.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|260|兵器研究|skill/atgunner/weaponexpert.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|261|超负荷装填|skill/atgunner/overcharge.skl|native_integrated_user_pending|已部署原生state+678读取新增level3，地下城12000ms，PVP0保持原无限；原三列保留；静态与两模式机码夹具通过，待用户实机；超负荷装填12秒/40秒(30%)；新增原生绑定level3，PVE12000ms/PVP0，原三列保留；持续由主控模式感知原生补丁消费|
|atgunner|263|光反应能量模块|skill/atgunner/solarmodulesystem.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|266|G-磁力弹|skill/atgunner/gmagnetic.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|267|M18阔剑地雷|skill/atgunner/m18claymore.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|268|镭射狙击|skill/atgunner/lockonsupport.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|270|光热反应|skill/atgunner/dualtrigger.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|271|开火|skill/atgunner/openfire.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|273|集束炸弹|skill/atgunner/fsc_7.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|274|脉冲雷达-63|skill/atgunner/apg-63.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|276|空投支援|skill/atgunner/mechadrop.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|277|HS-12等离子体发生器|skill/atgunner/hs12.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|278|高压电磁场|skill/atgunner/magneticfield.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|279|G-超级猎鹰|skill/atgunner/gspfalcon.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|306|卓越之力|skill/atgunner/instantrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|307|卓越之力|skill/atgunner/instantrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|308|卓越之力|skill/atgunner/instantrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|309|卓越之力|skill/atgunner/instantrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|310|觉醒之抉择|skill/atgunner/clueofawakening1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|311|觉醒之抉择|skill/atgunner/clueofawakening2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|312|觉醒之抉择|skill/atgunner/clueofawakening3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|313|觉醒之抉择|skill/atgunner/clueofawakening4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|314|超卓之心|skill/atgunner/temporaryrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|315|超卓之心|skill/atgunner/temporaryrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|316|超卓之心|skill/atgunner/temporaryrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|317|超卓之心|skill/atgunner/temporaryrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|332|机械原理|skill/atgunner/hightechnology.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|342|烟尘弹|skill/atgunner/atdustshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|344|锁链意志|skill/atgunner/chainenlighten.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|345|毁灭风暴|skill/atgunner/ruinationarea.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|346|盛放·绯红花园|skill/atgunner/crimsongarden.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|347|潘多拉1号|skill/atgunner/pandora_01.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|348|UHT-03爆炎喷火器|skill/atgunner/phlegethon.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|349|制胜·最终兵器|skill/atgunner/decisivebattle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|350|微型制导|skill/atgunner/microcontrol.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|351|超时空光耀加农炮|skill/atgunner/hyperflare.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|352|G-X星尘天穹|skill/atgunner/gxstardust.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|353|单兵推进器-02X|skill/atgunner/n-02x.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|354|空袭战略|skill/atgunner/standbyready.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|355|终解·制空霸权|skill/atgunner/definitesolution.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|406|X-2太阳神光炮|skill/atgunner/solarsystem.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|408|超真空弹 : 切利|skill/atgunner/chelli.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|410|光子霰雷发射器|skill/atgunner/photobilizer.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|411|机械指令|skill/atgunner/atholdandgo.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|412|系统常量 · 战斗服|skill/atgunner/battlesuit.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|413|近战 · 锁定连射|skill/atgunner/killconfirm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|414|系统常量 · 同步|skill/atgunner/synchronization.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|415|系统 · 战场信息|skill/atgunner/installbattlefieldinfo.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|416|保护模件 (缓冲)|skill/atgunner/paramshield.skl|modified|缓冲保护罩10秒/30秒；保留护盾容量，联动攻击刷新另列消费者风险|
|atgunner|417|近战 · 闪退射击|skill/atgunner/retreatshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|418|保护模件 (净化)|skill/atgunner/treated.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|419|战服 · 机动打击|skill/atgunner/closeenemy.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|420|战服 · 强袭目标|skill/atgunner/pointshootrev.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|421|装甲强化|skill/atgunner/enchantarmor.skl|modified|团队防护16秒/40秒，保留作战应对被动延时|
|atgunner|422|军械强化|skill/atgunner/enchantweapon.skl|modified|团队增伤12秒/40秒，保留作战应对被动延时|
|atgunner|423|近战 · 指定射击|skill/atgunner/pointshoot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|424|近战 · 爆刃突袭|skill/atgunner/zerodistance.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|425|机动强化|skill/atgunner/overclock.skl|modified|团队机动8秒/20秒，移速攻速施速数值保留|
|atgunner|426|军械强化 (进阶)|skill/atgunner/enchantweaponoverride.skl|modified|高阶军械增幅10秒/40秒，保留增幅率和形态|
|atgunner|427|战服 · 护盾冲击|skill/atgunner/breakthrough.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|428|战服 · 开拓射线|skill/atgunner/laserbreaching.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|429|系统 · 作战应对|skill/atgunner/defensesystem.skl|passive_coverage_preserved|保留小队强化延长军械/装甲的被动续期|
|atgunner|430|强袭策略 : 区域肃清|skill/atgunner/moas.skl|retained_or_excluded|奶枪觉醒33秒/160秒=20.6%，原生已限时|
|atgunner|431|保护模件 (黄金复苏)|skill/atgunner/c_aed.skl|retained_or_excluded|复活模件，不是持续战斗增益|
|atgunner|432|系统 · 区域防御|skill/atgunner/defcon.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|433|战服 · 歼灭行动|skill/atgunner/extermination.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|434|系统 · 限制解除|skill/atgunner/releasedevice.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|435|战服 · 超限压制|skill/atgunner/suppression.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|436|战服 · 超负荷炮|skill/atgunner/overpowerlaser.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|437|绝境策略 : 极限歼灭|skill/atgunner/noenemy.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|438|系统常量 · 战斗服 (改良型)|skill/atgunner/choicesuit.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|439|系统 · 临战编程|skill/atgunner/hardcoding.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|440|系统 · 孤军突破|skill/atgunner/breakpocket.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|441|空袭策略 : 神兵天降|skill/atgunner/halo.skl|retained_or_excluded|奶三觉43秒/270秒=15.9%，另分支20秒；保留已有更短爆发，不为下限加长|
|atgunner|442|卓越之力|skill/atgunner/instantrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|443|觉醒之抉择|skill/atgunner/clueofawakening5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|444|超卓之心|skill/atgunner/temporaryrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|451|ComboMastery|skill/common/combomastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|452|技能连招|skill/common/skillpresettype1.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|481|BasicAttackGrowType0|skill/atgunner/basicattackgrowtype0.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|482|BasicAttackGrowType1|skill/atgunner/basicattackgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|483|BasicAttackGrowType2|skill/atgunner/basicattackgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|484|BasicAttackGrowType3|skill/atgunner/basicattackgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|485|BasicAttackGrowType4|skill/atgunner/basicattackgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|486|BasicAttackGrowType5|skill/atgunner/basicattackgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|491|EquipmentSkillGrowType1|skill/atgunner/equipmentskillgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|492|EquipmentSkillGrowType2|skill/atgunner/equipmentskillgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|493|EquipmentSkillGrowType3|skill/atgunner/equipmentskillgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|494|EquipmentSkillGrowType3|skill/atgunner/equipmentskillgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|495|EquipmentSkillGrowType3|skill/atgunner/equipmentskillgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|501|唤醒|skill/atgunner/latentability.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|502|唤醒|skill/atgunner/latentability1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|503|唤醒|skill/atgunner/latentability2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|504|后跳|skill/common/tagin.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|505|后跳|skill/common/tagout.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atgunner|506|觉醒之抉择|skill/atgunner/clueofawakening.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atgunner|511|防具精通|skill/atgunner/armormasteryetc.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|1|尼巫的战术|skill/mage/enablefinishattack.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|2|魔法秀|skill/mage/magicaltempoup.skl|modified|施法加速与减冷却窗口12秒/40秒；TP最高35%额外持续仍为40.5%|
|mage|3|替身草人|skill/mage/warpondamage.skl|modified|保留脱身技能冷却和位移；拾取草人速度/召唤兽增益3秒，按最短11秒CD为27.3%，TP56%后42.5%|
|mage|4|龙牙|skill/mage/thrust.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|10|炫纹强压|skill/mage/chasersexplosion.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|11|魔法星弹|skill/mage/magicmissile.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|12|天击|skill/mage/upperswing.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|13|碎霸|skill/mage/swing.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|14|落花掌|skill/mage/handstrike.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|15|杰克爆弹|skill/mage/launchjol.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|16|冰霜雪人|skill/mage/launchfrosthead.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|17|光电鳗|skill/mage/launchfluorescent.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|18|暗影夜猫|skill/mage/launchblackcat.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|19|魔法记忆|skill/mage/castspeedup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|20|鞭挞|skill/mage/whip.skl|modified|保留3秒鞭挞攻击循环；召唤兽1.5秒短跟进增益为50%，保留绝对支配被动续时|
|mage|21|精灵召唤 : 亚德炎|skill/mage/summonspiritfire.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|22|精灵召唤 : 冰奈斯|skill/mage/summonspiritwater.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|23|精灵召唤 : 瑟冥特克|skill/mage/summonspiritdark.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|24|精灵召唤 : 雷沃斯|skill/mage/summonspiritlight.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|25|契约召唤 : 赫德尔|skill/mage/summonhodor.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|26|虚无之球|skill/mage/void.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|27|杰克降临|skill/mage/halloweenbuster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|28|驱散魔法|skill/mage/disenchant.skl|modified|保留驱散/减速动作与冷却；驱散成功的力量智力强化4秒，按最短11秒CD为36.4%|
|mage|29|元素点燃|skill/mage/elementalchain.skl|modified|元素点燃集中施法窗口12秒/40秒，单标志6秒；符文联动仍需由客户端计时链确认|
|mage|30|召唤兽跟随|skill/mage/followme.skl|retained_or_excluded|召唤兽跟随ON/OFF核心控制命令，防御附带命令；不把指令变成限时禁用|
|mage|31|雷旋|skill/mage/sunburst.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|32|元素奥义|skill/mage/elementalpotential.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|33|圣灵符文|skill/mage/mightyrune.skl|modified|仅简调主动地下城冷却40秒；原生/被动永久覆盖和自动续期按用户最新许可保留|
|mage|34|元素之门|skill/mage/thegate.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|35|战斗法师武器精通|skill/mage/battlemageweaponmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|36|棍棒精通|skill/mage/polemastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|37|魔法护盾|skill/mage/aurashield.skl|native_integrated_user_pending|已部署原生当前mode读取新level列，主appendage到期invalid；待用户实机确认主动状态与附属属性退场；主动增益12秒/40秒(30%)；新增独立主计时列，保留旧等级参数和PVP无限语义|
|mage|38|移动施法|skill/mage/moveoncast.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|39|炫纹发射|skill/mage/chaserlaunch.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|40|自动炫纹|skill/mage/chaserautocreate.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|41|远古魔法书|skill/mage/mpregenrateup.skl|modified|远古魔法书攻击增益12秒/40秒，保留MP相关列|
|mage|42|空中施放 : 杰克爆弹|skill/mage/launchjolonjump.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|43|挑衅人偶 : 舒露露|skill/mage/provocationdoll.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|44|契约召唤 : 桑德尔|skill/mage/summonsandor.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|45|契约召唤 : 袄索|skill/mage/summonauxo.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|46|契约召唤 : 路易丝|skill/mage/summonluis.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|47|精灵召唤 : 伊伽贝拉|skill/mage/summonecheverra.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|48|召唤兽强化|skill/mage/summonmonsteraura.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|49|精灵献祭|skill/mage/sacrificespirit.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|50|魔力印记|skill/mage/targetit.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|51|献祭攻击 : 亚德炎|skill/mage/sacrificespiritattackfire.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|52|献祭攻击 : 冰奈斯|skill/mage/sacrificespiritattackwater.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|53|献祭攻击 : 瑟冥特克|skill/mage/sacrificespiritattackdark.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|54|献祭攻击 : 雷沃斯|skill/mage/sacrificespiritattacklight.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|55|天雷|skill/mage/thundercalling.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|56|冰墙|skill/mage/wallofice.skl|retained_or_excluded|攻击/障碍物与范围内霸体减伤，非近常驻独立数值增益|
|mage|57|烈焰冲击|skill/mage/flamestrike.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|58|湮灭黑洞|skill/mage/nighthollow.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|59|极冰盛宴|skill/mage/arcticpiste.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|60|魔法护盾强化|skill/mage/aurashieldmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|65|圆舞棍|skill/mage/pokethrow.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|66|流星闪影击|skill/mage/randompiercestrike.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|67|战斗法师皮甲专精|skill/mage/fightleathermastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|68|强袭流星打|skill/mage/strengthhandstrike.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|69|煌龙偃月|skill/mage/dragonspear.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|70|第六元素|skill/mage/sestoelemento.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|71|蚀月附灵|skill/mage/eclipsehive.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|73|魔力增幅|skill/mage/elementalweak.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|74|陨星幻灭|skill/mage/elementalshower.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|75|灵魂支配|skill/mage/upgradesummonskill.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|76|精灵召唤 : 亡魂默克尔|skill/mage/summonspiritdarkhigher.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|77|精灵召唤 : 极光格雷林|skill/mage/summonspiritlighthigher.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|78|精灵召唤 : 冰影阿奎利斯|skill/mage/summonspiritwaterhigher.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|79|精灵召唤 : 火焰赫瑞克|skill/mage/summonspiritfirehigher.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|80|契约召唤 : 弗利特|skill/mage/summonbabydragon.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|81|召唤兽狂化|skill/mage/summonmonsterreckless.skl|modified|召唤兽集中爆发10秒/50秒，保留攻速、移速及增伤|
|mage|82|契约召唤 : 征服者卡西利亚斯|skill/mage/summoncasillas.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|83|{S08}<12::bellatrix_name>|skill/mage/bellatrix.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|84|斗神意志|skill/mage/combomastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|85|狂化黑月|skill/mage/blacklunatic.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|86|亲和法米利尔|skill/mage/friendlyfamiliar.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|87|雪人刨冰|skill/mage/jackfrosticewater.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|88|苦涩棒棒糖|skill/mage/bitterscandybar.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|89|魔幻粉末|skill/mage/broompowder.skl|retained_or_excluded|基础攻击/独立伤害/范围变更核心武器姿态，不是独立增伤短爆发|
|mage|91|扫把掌握|skill/mage/equipbroom.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|92|暗影斗篷|skill/mage/blackmantle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|93|改良舒露露|skill/mage/improvedshururu.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|94|传说召唤 : 月蚀之影|skill/mage/moonshadow.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|95|变异苍蝇拍|skill/mage/transformflapper.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|96|传说召唤 : 逆月者拉莫斯|skill/mage/summonramos.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|97|幸运棒棒糖|skill/mage/sweetcandybar.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|98|旋转扫把|skill/mage/broomspin.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|99|魔道酸雨云|skill/mage/acidcloud.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|100|改良魔法星弹|skill/mage/enhancedmagicmissile.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|101|熔岩药瓶|skill/mage/lavapotion.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|102|魔道学者皮甲专精|skill/mage/armormasteryleatherwc.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|103|反重力装置|skill/mage/antigravitystarter.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|104|冰霜钻孔车|skill/mage/megadrill.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|105|电鳗碰撞机|skill/mage/fluorecollider.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|106|暴炎加热炉|skill/mage/heatingfurnace.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|107|元素师布甲专精|skill/mage/armormasteryclothem.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|108|召唤师布甲专精|skill/mage/armormasteryclothsm.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|109|技艺融合|skill/mage/fusioncraft.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|110|成功预感|skill/mage/successpremonition.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|111|元素之幕|skill/mage/elementalcurtain.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|112|煌龙天临|skill/mage/dragonspearadvent.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|113|元素震荡|skill/mage/elementalquake.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|114|光电兔|skill/mage/electricrabbit.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|115|超级苍蝇拍|skill/mage/transformflapperex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|116|召唤兽净化|skill/mage/disactivestatus.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|117|闪击碎霸|skill/mage/swingex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|118|契约召唤 : 愤怒的桑德尔|skill/mage/summonsandorex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|119|精灵召唤 : 拉特利亚|skill/mage/summonspiritwaterex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|120|精灵召唤 : 瑟利斯特|skill/mage/summonspiritfireex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|121|精灵召唤 : 希德|skill/mage/summonspiritdarkex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|122|精灵召唤 : 艾丽西娅|skill/mage/summonspiritlightex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|123|超级炫纹|skill/mage/superchaser.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|124|贤者之石|skill/mage/lapisphilosophorum.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|125|双重锤击|skill/mage/doubleswing.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|126|战灵潜能|skill/mage/multirole.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|127|炫纹爆弹|skill/mage/timerbomb.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|128|炫纹进化|skill/mage/chaserevolution.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|129|召唤解除|skill/mage/unsummon.skl|retained_or_excluded|解除召唤即时指令，无持续增益|
|mage|130|连击精通|skill/mage/comboinstinct.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|167|苍蝇拍 : 魔法禁锢|skill/mage/clearflapper.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|168|束缚印记|skill/mage/throwstickytrap.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|169|后跳|skill/mage/backstep.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|170|强化 - 后跳|skill/common/escapebackstep.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|174|基础精通|skill/mage/basicattackup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|175|跃翔|skill/mage/jumppowerup.skl|modified|跳跃机动增益保持10秒，冷却20秒，覆盖50%|
|mage|179|物品分解|skill/mage/disjointitem.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|181|精工|skill/mage/compoundcraft.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|182|纺织|skill/mage/compoundweaving.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|183|机械|skill/mage/compoundmachine.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|184|炼金|skill/mage/compoundchemistry.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|185|皮甲精通|skill/mage/armormasteryleather.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|186|暴击|skill/mage/physicalcriticalhitup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|187|布甲精通|skill/mage/armormasterycloth.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|190|受身蹲伏|skill/mage/quickstanding.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|195|魔道学助手|skill/mage/homunculus.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|196|板甲精通|skill/mage/armormasteryplate.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|197|攻击类型转换|skill/mage/conversion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|198|召唤兽传送|skill/mage/massteleport.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|199|引爆试验|skill/mage/emergencyescape.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|200|公会 : 增加角色属性|skill/mage/statusup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|201|极速成长|skill/mage/experienceup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|191|附魔|skill/mage/enchant.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|192|制作召唤人偶|skill/mage/dollmaking.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|193|炼金术|skill/mage/alchemy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|194|开启分解商店|skill/mage/opendisjointshop.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|242|超级棒棒糖|skill/mage/lollipopcrush.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|245|乌洛波洛斯之环|skill/mage/uroboros.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|247|使徒化身|skill/mage/avatar.skl|retained_or_excluded|觉醒变身40秒/170秒=23.5%，原生已为限时爆发|
|mage|300|使徒封印|skill/mage/avatarpassive.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|301|贝亚娜之蜕|skill/mage/bellatrixconversion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|302|伺机而动|skill/mage/summonmonsterwait.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|303|煌龙乱舞|skill/mage/dragondance.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|304|使徒之舞|skill/mage/avatardance.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|305|星纹陨爆|skill/mage/quasarexplosion.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|306|战斗本能|skill/mage/goddessofwar.skl|modified|战斗本能增伤12秒/40秒|
|mage|307|圣灵水晶|skill/mage/crystalofovermind.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|308|心灵感应|skill/mage/communion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|309|绝对支配|skill/mage/dominionpowerup.skl|passive_coverage_preserved|保留绝对支配给予鞭挞的20秒被动延时|
|mage|310|支配之环|skill/mage/ringofdomination.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|311|契约召唤 : 牛头王库鲁塔|skill/mage/summonkruta.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|312|咒令 : 愤怒咆哮|skill/mage/repeatedsmashofrage.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|313|精灵召唤 : 融合精灵海伊伦|skill/mage/summonheilrom.skl|passive_coverage_preserved|保留海伊伦VP赋予鞭挞无限持续的机制|
|mage|314|咒令 : 逆月之蚀|skill/mage/bugfall.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|315|召唤下级精灵|skill/mage/summonspirit.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|316|属性精通|skill/mage/elementmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|317|天雷冲击|skill/mage/thunderstrikeex.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|319|解除变身|skill/mage/returntobm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|320|炫纹|skill/mage/chaser.skl|retained_or_excluded|核心资源生成和命中被动增益；0.5秒发射循环，改CD会破坏职业资源|
|mage|321|炫纹簇|skill/mage/chasercluster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|330|小魔女的偏爱|skill/mage/favoritism.skl|modified|团队生存增益16秒/40秒，偏爱选择与数值保留；保留篮子续时|
|mage|331|人偶篮子|skill/mage/dollbasket.skl|passive_coverage_preserved|保留人偶技能延长禁术吟咏/偏爱的被动续期|
|mage|332|火热的爱意|skill/mage/hotlove.skl|modified|速度跟进增益6秒/20秒；爱之刺痛VP的50%持续加成后9秒/20秒为45%|
|mage|333|蔷薇藤鞭|skill/mage/harvesting.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|334|疯熊守护|skill/mage/maddyguard.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|335|禁术吟咏|skill/mage/forbiddencurse.skl|modified|团队攻击增益12秒/40秒，保留篮子与吐息续时|
|mage|336|疯疯熊坠击|skill/mage/jumpingbearpress.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|337|疯狂召唤|skill/mage/destinypuppet.skl|modified|禁术增幅基础6秒/40秒；按用户最新口径保留击杀与VP续时|
|mage|338|蔷薇囚狱|skill/mage/thornvinehold.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|339|爱之急救|skill/mage/firstaidoflove.skl|retained_or_excluded|持续治疗8秒/40秒(20%)，原生已限时且非近常驻增伤|
|mage|340|变大吧！ 疯疯熊|skill/mage/madthebig.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|341|林中小屋|skill/mage/blackthorntree.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|342|少女的爱|skill/mage/smalldevil.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|343|开幕！ 人偶剧场|skill/mage/marionette.skl|retained_or_excluded|奶觉醒31秒/160秒=19.4%，原生已限时|
|mage|344|人偶戏法|skill/mage/hex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|345|永恒的占据|skill/mage/eternalpossession.skl|retained_or_excluded|复活与复活后保护，不是独立近常驻BUFF|
|mage|346|哇咔咔！|skill/mage/terribleroar.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|347|冥月绽放|skill/mage/roseindark.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|348|苦痛庭院|skill/mage/painfulgarden.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|349|咆哮吧！ 疯疯熊|skill/mage/curseofterrorbear.skl|passive_coverage_preserved|保留吐息给队友增益45秒续期及VP增量|
|mage|350|欢迎光临人偶之森|skill/mage/woodsofpuppet.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|364|小魔女板甲专精|skill/mage/armormasteryplateenchantress.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|365|别过来！|skill/mage/keepout.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|366|玫瑰藤蔓|skill/mage/rosevine.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|367|细心缝补|skill/mage/sewing.skl|retained_or_excluded|即时治疗和驱散，不是持续增益|
|mage|368|黑魔法扫把|skill/mage/darkmagicbroom.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|369|人偶操纵者|skill/mage/puppeteer.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|370|疯狂乱抓|skill/mage/madmadslash.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|371|邪恶的好奇心|skill/mage/wickedcuriosity.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|372|疯熊火箭拳|skill/mage/madstraight.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|374|卓越之力|skill/mage/instantrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|375|卓越之力|skill/mage/instantrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|376|卓越之力|skill/mage/instantrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|377|卓越之力|skill/mage/instantrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|378|卓越之力|skill/mage/instantrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|379|觉醒之抉择|skill/mage/clueofawakening1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|380|觉醒之抉择|skill/mage/clueofawakening2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|381|觉醒之抉择|skill/mage/clueofawakening3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|382|觉醒之抉择|skill/mage/clueofawakening4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|383|觉醒之抉择|skill/mage/clueofawakening5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|384|超卓之心|skill/mage/temporaryrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|385|超卓之心|skill/mage/temporaryrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|386|超卓之心|skill/mage/temporaryrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|387|超卓之心|skill/mage/temporaryrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|388|超卓之心|skill/mage/temporaryrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|389|元素之源|skill/mage/assimilate.skl|passive_coverage_preserved|保留元素之源使元素标志不消失；不再拆高级被动永久覆盖|
|mage|390|光与暗的交响|skill/mage/thunderrage.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|391|宇宙寂灭 : 冰火之歌|skill/mage/cosmiccalamity.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|392|逆月|skill/mage/posticusluna.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|393|至高精灵王|skill/mage/highestecheverra.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|394|魔月·德拉里昂|skill/mage/dellalionofpredation.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|395|太古之力|skill/mage/armonia.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|396|炫纹之源 : 太古神光|skill/mage/layofprimitive.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|397|太古化身|skill/mage/precencia.skl|retained_or_excluded|太古变身约38.6秒/170秒=22.7%，原生已限时|
|mage|398|太古星河·殒灭|skill/mage/exticion.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|399|粉红糖果|skill/mage/redcandy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|400|糖果大作战 : 捣蛋杰克|skill/mage/jackohalloween.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|401|糖果大作战 : 精怪乐园|skill/mage/arsmagna.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|402|不祥的微笑|skill/mage/sinistersmilingeyes.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|403|挚爱囚笼|skill/mage/displaylove.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|404|终幕！ 人偶剧场|skill/mage/lastoneact.skl|retained_or_excluded|奶三觉41秒/270秒=15.2%，另分支20秒；保留已有更短爆发，不为下限加长|
|mage|405|必杀剑·千鬼杀|skill/mage/casillasfinishattack.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|406|一骑当千碎霸|skill/mage/avatarfinish.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|412|御敌之刺|skill/mage/rejectthorn.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|413|爱之刺痛|skill/mage/affectionsting.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|416|实战型替身草人|skill/mage/warpondamagebm.skl|modified|保留实战草人动作/冷却；速度强化2秒，按最短6秒CD为33.3%|
|mage|451|ComboMastery|skill/common/combomastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|452|技能连招|skill/common/skillpresettype1.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|481|BasicAttackGrowType0|skill/mage/basicattackgrowtype0.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|482|BasicAttackGrowType1|skill/mage/basicattackgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|483|BasicAttackGrowType2|skill/mage/basicattackgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|484|BasicAttackGrowType3|skill/mage/basicattackgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|485|BasicAttackGrowType4|skill/mage/basicattackgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|486|BasicAttackGrowType5|skill/mage/basicattackgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|491|EquipmentSkillGrowType1|skill/mage/equipmentskillgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|492|EquipmentSkillGrowType2|skill/mage/equipmentskillgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|493|EquipmentSkillGrowType3|skill/mage/equipmentskillgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|494|EquipmentSkillGrowType4|skill/mage/equipmentskillgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|495|EquipmentSkillGrowType5|skill/mage/equipmentskillgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|501|唤醒|skill/mage/latentability.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|502|唤醒|skill/mage/latentability1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|503|唤醒|skill/mage/latentability2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|504|后跳|skill/common/tagin.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|505|后跳|skill/common/tagout.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|mage|506|觉醒之抉择|skill/mage/clueofawakening.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|511|防具精通|skill/mage/armormasteryetc.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|1|魔法旋风|skill/atmage/windstrike.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|2|雷光链|skill/atmage/chainlightning.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|3|冰晶坠|skill/atmage/crystalattack.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|4|暗域扩张|skill/atmage/darkchange.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|5|属性变换|skill/atmage/elementalchange.skl|retained_or_excluded|魔法球属性选择/基础动作核心姿态，非独立数值爆发|
|atmage|6|地炎|skill/atmage/fireroad.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|7|冰霜之径|skill/atmage/iceroad.skl|native_integrated_user_pending|已部署原生当前mode读取新level列，主appendage到期invalid；待用户实机确认主动状态与附属属性退场；主动增益12秒/40秒(30%)；新增独立主计时列，保留旧等级参数和PVP无限语义|
|atmage|8|冰魄剑|skill/atmage/icesword.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|9|幽冥火|skill/atmage/holonglight.skl|modified|防护与可发射幽冥火9秒/30秒；即使旧TP九级54%续时也仅46.2%|
|atmage|10|破冰飞刃|skill/atmage/pieceofice.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|11|旋炎破|skill/atmage/flamecircle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|12|冰魄锤击|skill/atmage/icebighammer.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|13|冰雪风暴|skill/atmage/blizzardstorm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|14|冰晶之浴|skill/atmage/icearea.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|15|旋冰穿刺|skill/atmage/icecrash.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|16|冰魄之弓|skill/atmage/brokenarrow.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|17|擒拿掌|skill/atmage/pushout.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|18|元素炮|skill/atmage/magiccannon.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|19|元素环绕|skill/atmage/magicshield.skl|modified|元素护盾10秒/40秒；旧TP最多额外7秒后42.5%，属性与防御强度保留|
|atmage|20|瞬移|skill/atmage/teleport.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|21|寒冰连枪|skill/atmage/fallenblossoms.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|22|冰之领悟|skill/atmage/expression.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|23|冰魄旋枪|skill/atmage/turnwindmill.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|24|黑暗禁域|skill/atmage/darknessmantle.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|25|魔球连射|skill/atmage/multishot.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|26|魔法冰球|skill/atmage/watercannon.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|27|旋火盾|skill/atmage/firepillar.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|28|魔力燃烧|skill/atmage/manaburst.skl|modified|高增伤且增耗的魔力燃烧10秒/50秒|
|atmage|29|雷光屏障|skill/atmage/lightningwall.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|30|元素轰炸|skill/atmage/elementalrain.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|31|寒冰之境|skill/atmage/resonance.skl|modified|寒冰之境增伤12秒/40秒|
|atmage|32|极冰绽放|skill/atmage/iceman.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|33|不死之身|skill/atmage/diehard.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|34|元素融合|skill/atmage/elementalfusion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|35|冰之印|skill/atmage/iceelementalattack.skl|retained_or_excluded|普攻动作与冰刺核心姿态，不能为短BUFF改变整个攻击体系|
|atmage|36|元素爆破师布甲专精|skill/atmage/armormasteryclotheb.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|37|冰结师皮甲专精|skill/atmage/armormasteryleathergm.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|47|刃风|skill/atmage/windblades.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|48|千旋冰轮破|skill/atmage/icechakram.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|49|幻魔四重奏|skill/atmage/elementalbuster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|50|冰封奥义|skill/atmage/tundrasoul.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|51|元素爆发|skill/atmage/elementalchain.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|52|极冰领域|skill/atmage/overfreezeextension.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|53|冰之技艺|skill/atmage/icecraft.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|54|水晶剑|skill/atmage/crystalblade.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|55|冰武精通|skill/atmage/frozenweaponmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|56|碎冰破|skill/atmage/shardmagnum.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|57|永罪冰狱|skill/atmage/judekatheeternal.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|58|冰舞乱击|skill/atmage/pinpointrush.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|60|冰凌破|skill/atmage/iceorbex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|61|元素浓缩球|skill/atmage/concentrate.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|62|元素幻灭|skill/atmage/elementalstrikeex.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|63|千里冰封|skill/atmage/icefield.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|64|元素禁断|skill/atmage/elementalbombing.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|65|黑暗之眼|skill/atmage/abyss.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|66|元素之力|skill/atmage/elementalforce.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|67|黑瞳|skill/atmage/darkeye.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|68|聚能魔炮|skill/atmage/convergencecannon.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|69|元素禁域|skill/atmage/elementalfield.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|70|末日湮灭|skill/atmage/armageddonstrike.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|71|疾风掌控|skill/atmage/windmaster.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|72|狂风冲刺|skill/atmage/sonicmove.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|73|回风斩|skill/atmage/windcut.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|74|游离之风|skill/atmage/tornado.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|75|流风诀|skill/atmage/windiness.skl|modified|进攻与防守复合流风诀10秒/50秒|
|atmage|76|风鸣冲击|skill/atmage/windblaster.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|77|朔风牵引|skill/atmage/vacuum.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|78|双翼风刃|skill/atmage/hurricane.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|79|真空旋风破|skill/atmage/ragingwind.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|80|风暴之拳|skill/atmage/stormstrikes.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|81|风暴之眼|skill/atmage/eyeofstorm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|82|万象风龙阵|skill/atmage/godwind.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|83|御风之力|skill/atmage/powerofwindgod.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|84|疾风瞬影闪|skill/atmage/galehighway.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|85|风卷残云|skill/atmage/stormquake.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|86|次元 : 坠落|skill/atmage/accident.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|88|超然感知|skill/atmage/oversense.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|89|次元边界|skill/atmage/eventhorizen.skl|retained_or_excluded|下一技能的次元石形态选择，核心资源指令，无持续BUFF窗口|
|atmage|90|乖离 : 虚无|skill/atmage/dimensionhollow.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|91|次元之乖离扫把精通|skill/atmage/mysophobia.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|93|乖离 : 迷雾|skill/atmage/crowlingmyst.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|94|次元扭曲装置|skill/atmage/distortionact.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|95|次元 : 虚影|skill/atmage/silhouette.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|96|次元 : 离子束|skill/atmage/dimensionlay.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|97|次元 : 跃迁|skill/atmage/dimensionleap.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|98|时空壁障|skill/atmage/delusion.skl|modified|时空壁障攻击增益12秒/40秒|
|atmage|99|次元 : 万花镜|skill/atmage/kaledoscope.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|100|次元 : 粒子风暴|skill/atmage/dimensionbomb.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|101|乖离 : 禁忌之奈雅丽|skill/atmage/summonnyarly.skl|retained_or_excluded|代施放技能的核心召唤物，独攻是伴随存在收益|
|atmage|102|奈雅丽的茶歇时间|skill/atmage/teatime.skl|retained_or_excluded|召唤兽停攻ON/OFF命令及附带MP恢复，核心召唤控制|
|atmage|103|次元 : 思维聚爆|skill/atmage/paradigmdito.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|104|乖离 : 魅魔之舞|skill/atmage/harlequin.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|105|乖离 : 异界蜂群|skill/atmage/swarm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|106|次元 : 粒子波|skill/atmage/positron.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|107|虚空之力|skill/atmage/fate.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|108|乖离 : 扭曲之恐惧|skill/atmage/horror.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|109|次元 : 时空磁场|skill/atmage/corrido.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|110|乖离 : 禁锢|skill/atmage/cheekit.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|111|血蝠之袭|skill/atmage/liliac.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|112|鲜血皮甲专精|skill/atmage/armormasteryleatherbm.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|113|鲜血融合|skill/atmage/blood.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|114|鲜血之誓|skill/atmage/deadhands.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|115|赤影步|skill/atmage/creeping.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|116|血翼突击|skill/atmage/bloodwing.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|117|血蝠之舞|skill/atmage/lilroi.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|118|猩红狩猎|skill/atmage/shikaree.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|119|赤红燃烧|skill/atmage/bloodburn.skl|modified|高增伤赤红燃烧10秒/50秒|
|atmage|120|狱血之犬|skill/atmage/hellberus.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|121|鲜血长枪|skill/atmage/offering.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|122|狱血之牙|skill/atmage/fang.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|123|绯红之狱|skill/atmage/torment.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|124|噬魂囚笼|skill/atmage/soulsteel.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|125|隐行之噬|skill/atmage/corruption.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|126|赤狱之力|skill/atmage/abandon.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|127|伯爵之歌|skill/atmage/tepes.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|128|地狱冥犬|skill/atmage/phantombale.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|129|魔仆召唤 : 狱犬|skill/atmage/rumbledog.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|133|血翼绽放|skill/atmage/marauder.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|130|虚妄之火|skill/atmage/flameofdelusion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|131|疾风皮甲专精|skill/atmage/armormasteryleathersm.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|132|次元布甲专精|skill/atmage/armormasteryclothdw.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|134|鲜血之殇|skill/atmage/trueblood.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|135|死亡之握|skill/atmage/fatality.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|136|血界彼岸|skill/atmage/bloodstream.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|137|风神诀|skill/atmage/secendwind.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|138|游龙惊风破|skill/atmage/spiralpress.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|139|九霄风雷|skill/atmage/violentstorm.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|140|无限风域|skill/atmage/finaltempest.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|141|混沌源能石|skill/atmage/sth.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|142|次元 : 奇点|skill/atmage/dforce.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|143|乖离 : 沉沦|skill/atmage/atg.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|144|禁断之盛宴|skill/atmage/forbiddenparty.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|145|异瞳|skill/atmage/wickedoddeye.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|146|聚魔轰击|skill/atmage/convergencereact.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|147|启源·微观宇宙|skill/atmage/microuniverse.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|148|冰凝之魂|skill/atmage/frosthunt.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|149|极冰猎魔斩|skill/atmage/glaciesedge.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|150|永劫 : 纳斯特隆德|skill/atmage/nastrond.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|151|猩红之眼|skill/atmage/bloodbyss.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|152|血翼蔽空|skill/atmage/bloodstinger.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|153|血域帷幕·陨灭|skill/atmage/extremityperish.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|154|初始之风|skill/atmage/genesisventus.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|155|怒风狂涌|skill/atmage/turbulentrumble.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|156|风之极·永坠|skill/atmage/aracan.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|157|古史记忆|skill/atmage/akashic.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|158|乖离 : 边缘之兽|skill/atmage/hounds.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|159|未明·次元崩坏|skill/atmage/outergod.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|169|后跳|skill/atmage/backstep.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|170|强化 - 后跳|skill/common/escapebackstep.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|172|轻甲精通|skill/atmage/armormasterylight.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|173|重甲精通|skill/atmage/armormasteryheavy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|174|基础精通|skill/atmage/basicattackup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|175|跃翔|skill/atmage/jumppowerup.skl|modified|跳跃机动增益保持10秒，冷却20秒，覆盖50%|
|atmage|179|物品分解|skill/atmage/disjointitem.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|181|精工|skill/atmage/compoundcraft.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|182|纺织|skill/atmage/compoundweaving.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|183|机械|skill/atmage/compoundmachine.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|184|炼金|skill/atmage/compoundchemistry.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|185|皮甲精通|skill/atmage/armormasteryleather.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|186|暴击|skill/atmage/physicalcriticalhitup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|187|布甲精通|skill/atmage/armormasterycloth.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|190|受身蹲伏|skill/atmage/quickstanding.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|195|生命之源|skill/atmage/basichpmaxup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|196|板甲精通|skill/atmage/armormasteryplate.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|197|攻击类型转换|skill/atmage/conversion.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|200|公会 : 增加角色属性|skill/atmage/statusup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|201|极速成长|skill/atmage/experienceup.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|191|附魔|skill/atmage/enchant.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|192|制作召唤人偶|skill/atmage/dollmaking.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|193|炼金术|skill/atmage/alchemy.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|194|开启分解商店|skill/atmage/opendisjointshop.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|511|防具精通|skill/atmage/armormasteryetc.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|243|疾风之棍棒精通|skill/atmage/stickmastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|286|卓越之力|skill/atmage/instantrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|287|卓越之力|skill/atmage/instantrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|288|卓越之力|skill/atmage/instantrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|289|卓越之力|skill/atmage/instantrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|290|卓越之力|skill/atmage/instantrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|291|觉醒之抉择|skill/atmage/clueofawakening1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|292|觉醒之抉择|skill/atmage/clueofawakening2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|293|觉醒之抉择|skill/atmage/clueofawakening3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|294|觉醒之抉择|skill/atmage/clueofawakening4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|295|觉醒之抉择|skill/atmage/clueofawakening5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|296|超卓之心|skill/atmage/temporaryrealization1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|297|超卓之心|skill/atmage/temporaryrealization2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|298|超卓之心|skill/atmage/temporaryrealization3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|299|超卓之心|skill/atmage/temporaryrealization4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|300|超卓之心|skill/atmage/temporaryrealization5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|301|风之意志|skill/atmage/harbinger.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|302|血之共鸣|skill/atmage/bloodhone.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|303|元素循环|skill/atmage/elementunderstand.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|451|ComboMastery|skill/common/combomastery.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|452|技能连招|skill/common/skillpresettype1.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|481|BasicAttackGrowType0|skill/atmage/basicattackgrowtype0.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|482|BasicAttackGrowType1|skill/atmage/basicattackgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|483|BasicAttackGrowType2|skill/atmage/basicattackgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|484|BasicAttackGrowType3|skill/atmage/basicattackgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|485|BasicAttackGrowType4|skill/atmage/basicattackgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|486|BasicAttackGrowType5|skill/atmage/basicattackgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|491|EquipmentSkillGrowType1|skill/atmage/equipmentskillgrowtype1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|492|EquipmentSkillGrowType2|skill/atmage/equipmentskillgrowtype2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|493|EquipmentSkillGrowType3|skill/atmage/equipmentskillgrowtype3.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|494|EquipmentSkillGrowType4|skill/atmage/equipmentskillgrowtype4.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|495|EquipmentSkillGrowType3|skill/atmage/equipmentskillgrowtype5.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|501|唤醒|skill/atmage/latentability.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|502|唤醒|skill/atmage/latentability1.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|503|唤醒|skill/atmage/latentability2.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|atmage|504|后跳|skill/common/tagin.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|505|后跳|skill/common/tagout.skl|excluded_other_active|直接攻击、召唤/持续攻击对象、控制、动作指令或恢复；非近常驻数值BUFF|
|atmage|506|觉醒之抉择|skill/atmage/clueofawakening.skl|excluded_passive|非主动持续BUFF；伤害/机制被动，保留常驻效果|
|mage|—||skill/mage/chaserautocreate.skl|excluded_unregistered_legacy|现役mageskill.lst无注册，技能树和角色不能取得；前者虽有duration但不是实际消费者，后者为旧炫纹核心强化|
|mage|—||skill/mage/chaserevolution.skl|excluded_unregistered_legacy|现役mageskill.lst无注册，技能树和角色不能取得；前者虽有duration但不是实际消费者，后者为旧炫纹核心强化|

统计：{"retained_or_excluded": 37, "excluded_other_active": 436, "excluded_passive": 385, "modified": 42, "native_integrated_user_pending": 4, "passive_coverage_preserved": 7, "excluded_unregistered_legacy": 2}
